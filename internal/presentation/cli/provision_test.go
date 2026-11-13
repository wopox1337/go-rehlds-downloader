package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/config"
)

const provisionFixtureCatalog = `
catalog:
  id: mods
games:
  - id: cstrike
    name: Counter-Strike 1.6
components:
  - id: csdm
    name: CSDM
    versions:
      - version: "1.0.0"
      - version: "1.5.0"
    sources:
      - kind: github
        url: https://github.com/example/csdm
profiles:
  - id: min
    components:
      - csdm@1.0.0
      - rehlds
`

// newProvisionTestRoot wires a root command whose application provider builds
// a real application graph over the fixture catalog (no network is touched by
// resolve; plan/install fail at resolution before any release lookup when the
// selection is invalid).
func newProvisionTestRoot(t *testing.T) *cobra.Command {
	t.Helper()
	dir := t.TempDir()
	catalogPath := filepath.Join(dir, "extra.yaml")
	if err := os.WriteFile(catalogPath, []byte(provisionFixtureCatalog), 0o644); err != nil {
		t.Fatalf("write catalog: %v", err)
	}
	return NewRootCommand(func(*cobra.Command, []string) int { return 0 },
		WithApplication(func(*cobra.Command) (*app.Application, error) {
			return app.New(app.Options{Catalogs: []string{catalogPath}})
		}),
		WithManifests(config.NewManifestLoader()),
	)
}

// newInstallFixtureRoot keeps the install path fully local: the catalog points
// to an httptest archive, while the real app graph resolves, downloads and
// installs it. It is intentionally not a mock of the application boundary.
func newInstallFixtureRoot(t *testing.T, archiveURL string) *cobra.Command {
	t.Helper()
	dir := t.TempDir()
	catalogPath := filepath.Join(dir, "fixture.yaml")
	catalog := fmt.Sprintf(`
catalog:
  id: fixture
games:
  - id: cstrike
    name: Counter-Strike 1.6
components:
  - id: demo
    name: Demo component
    games: [cstrike]
    sources:
      - kind: http
        url: %q
    install_plan:
      - op: extract
        from: payload.txt
        to: cstrike/addons/demo/payload.txt
`, archiveURL)
	if err := os.WriteFile(catalogPath, []byte(catalog), 0o644); err != nil {
		t.Fatalf("write fixture catalog: %v", err)
	}
	return NewRootCommand(func(*cobra.Command, []string) int { return 0 },
		WithApplication(func(*cobra.Command) (*app.Application, error) {
			return app.New(app.Options{Catalogs: []string{catalogPath}})
		}),
		WithManifests(config.NewManifestLoader()),
	)
}

func writeProvisionManifest(t *testing.T, doc string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "server.yaml")
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return path
}

func runProvision(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return runProvisionRoot(t, newProvisionTestRoot(t), args...)
}

func runProvisionRoot(t *testing.T, root *cobra.Command, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	err := root.ExecuteContext(context.Background())
	code := 0
	if err != nil {
		var exitErr *ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.Code
		} else {
			code = -1
		}
	}
	return code, out.String(), errOut.String()
}

func TestInstallCommandEndToEndWithLocalArchive(t *testing.T) {
	archive := fixtureZip(t, map[string]string{"payload.txt": "installed by cli integration test\n"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			w.Header().Set("Content-Length", fmt.Sprint(len(archive)))
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(archive)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	outputDir := t.TempDir()
	root := newInstallFixtureRoot(t, srv.URL+"/fixture.zip")
	code, out, errOut := runProvisionRoot(t, root, "install", "--component", "fixture:demo", "--output", outputDir)
	if code != 0 {
		t.Fatalf("install exit = %d, stdout=%q stderr=%q", code, out, errOut)
	}
	if !strings.Contains(out, "1 archive installed") {
		t.Errorf("summary = %q", out)
	}
	installedPath := filepath.Join(outputDir, "dist", "cstrike", "addons", "demo", "payload.txt")
	contents, err := os.ReadFile(installedPath)
	if err != nil {
		t.Fatalf("read installed file: %v", err)
	}
	if got, want := string(contents), "installed by cli integration test\n"; got != want {
		t.Errorf("installed contents = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "fixture.zip")); !os.IsNotExist(err) {
		t.Errorf("archive should be removed by default, stat error = %v", err)
	}
}

func fixtureZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, contents := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(contents)); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestResolveCommandWithManifest(t *testing.T) {
	path := writeProvisionManifest(t, "schema_version: 1\ngame: cstrike\nplatform: linux\nprofile: mods:min\n")
	code, out, errOut := runProvision(t, "resolve", "--catalog", t.Name()+"-unused", "--manifest", path)
	_ = errOut
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, want := range []string{"Resolved 2 components", "rehlds", "mods:csdm", "1.0.0", "[pinned]", "Counter-Strike 1.6"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestResolveCommandJSONOutput(t *testing.T) {
	path := writeProvisionManifest(t, "schema_version: 1\ngame: cstrike\nplatform: linux\nprofile: mods:min\n")
	code, out, _ := runProvision(t, "resolve", "--manifest", path, "--json")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	var result struct {
		Target struct {
			Game string `json:"game"`
			OS   string `json:"os"`
		} `json:"target"`
		Components []struct {
			ID      string `json:"id"`
			Version string `json:"version"`
			Pinned  bool   `json:"pinned"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if result.Target.Game != "cstrike" || result.Target.OS != "linux" {
		t.Errorf("target = %+v", result.Target)
	}
	if len(result.Components) != 2 {
		t.Fatalf("components = %+v", result.Components)
	}
	var csdm, rehlds bool
	for _, c := range result.Components {
		switch {
		case c.ID == "mods:csdm":
			csdm = c.Version == "1.0.0" && c.Pinned
		case c.ID == "rehlds":
			rehlds = c.Version != "" && !c.Pinned
		}
	}
	if !csdm || !rehlds {
		t.Errorf("components = %+v, want pinned csdm and unpinned rehlds", result.Components)
	}
}

func TestResolveUnknownComponentExit3(t *testing.T) {
	code, _, errOut := runProvision(t, "resolve", "--component", "nope_mod")
	if code != 3 {
		t.Errorf("exit = %d, want 3 (resolution failure)", code)
	}
	if !strings.Contains(errOut, "unknown component") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestResolveSelectionUsageErrorsExit2(t *testing.T) {
	if code, _, _ := runProvision(t, "resolve"); code != 2 {
		t.Errorf("nothing selected: exit = %d, want 2", code)
	}
	if code, _, _ := runProvision(t, "resolve", "--component", "rehlds", "--manifest", "x.yaml"); code != 2 {
		t.Errorf("--component with --manifest: exit = %d, want 2", code)
	}
	if code, _, errOut := runProvision(t, "resolve", "--component", "rehlds", "--os", "amiga"); code != 2 {
		t.Errorf("bad --os value: exit = %d, want 2 (stderr %q)", code, errOut)
	}
	if code, _, _ := runProvision(t, "resolve", "--manifest", filepath.Join(t.TempDir(), "missing.yaml")); code != 2 {
		t.Errorf("missing manifest file: exit = %d, want 2", code)
	}
	if code, _, errOut := runProvision(t, "resolve", "--manifest", writeProvisionManifest(t, "schema_version: 9\ncomponents:\n  - rehlds\n")); code != 2 {
		t.Errorf("invalid manifest document: exit = %d, want 2 (stderr %q)", code, errOut)
	}
}

// TestResolveAllFlag selects every catalog component, mirroring the root
// flow's --all semantics.
func TestResolveAllFlag(t *testing.T) {
	code, out, _ := runProvision(t, "resolve", "--all")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, id := range []string{"rehlds", "regamedll", "metamod_r", "reapi", "mods:csdm"} {
		if !strings.Contains(out, id) {
			t.Errorf("output missing %q:\n%s", id, out)
		}
	}
}

func TestProvisionGameFlagOverridesManifest(t *testing.T) {
	path := writeProvisionManifest(t, "schema_version: 1\ngame: cstrike\ncomponents:\n  - rehlds\n")
	// The override targets an unknown game id -> invalid input, exit 2.
	if code, _, errOut := runProvision(t, "resolve", "--manifest", path, "--game", "quake"); code != 2 {
		t.Errorf("exit = %d, want 2 (stderr %q)", code, errOut)
	}
	// Overriding with a known game keeps the flow green.
	if code, out, _ := runProvision(t, "resolve", "--manifest", path, "--game", "cstrike"); code != 0 || !strings.Contains(out, "Counter-Strike 1.6") {
		t.Errorf("known-game override: exit=%d out=%q", code, out)
	}
}

func TestPlanUnknownComponentFailsBeforeNetwork(t *testing.T) {
	code, _, errOut := runProvision(t, "plan", "--component", "nope_mod")
	if code != 3 {
		t.Errorf("exit = %d, want 3", code)
	}
	if !strings.Contains(errOut, "unknown component") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestInstallUnknownComponentFailsBeforeDownload(t *testing.T) {
	code, _, errOut := runProvision(t, "install", "--component", "nope_mod")
	if code != 3 {
		t.Errorf("exit = %d, want 3", code)
	}
	if !strings.Contains(errOut, "unknown component") {
		t.Errorf("stderr = %q", errOut)
	}
}

// TestProvisionCommandsAreRegistered guards the command surface (#40 model):
// all three subcommands exist and expose the shared selection flags.
func TestProvisionCommandsAreRegistered(t *testing.T) {
	root := newProvisionTestRoot(t)
	for _, name := range []string{"resolve", "plan", "install"} {
		sub, _, err := root.Find([]string{name})
		if err != nil || sub == nil || sub.Name() != name {
			t.Fatalf("%s command not registered: %v", name, err)
		}
		for _, flag := range []string{"manifest", "component", "all", "os", "game"} {
			if sub.Flags().Lookup(flag) == nil {
				t.Errorf("%s: missing --%s flag", name, flag)
			}
		}
	}
}
