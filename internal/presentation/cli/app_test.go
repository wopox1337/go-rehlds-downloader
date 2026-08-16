package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
)

func TestProgressRendererKeepsInternalStagesOnOneLiveLine(t *testing.T) {
	components := []entity.Component{
		{ID: "rehlds", Name: "ReHLDS", Sources: []entity.ComponentSource{{}}},
		{ID: "reapi", Name: "ReAPI", Sources: []entity.ComponentSource{{}}, InstallPlan: entity.InstallPlan{{Kind: entity.OpPatch}}},
	}
	var output bytes.Buffer
	progress := newProgressRenderer(&output, components, entity.OSLinux)

	progress.Report("rehlds", 512, 1024, "")
	progress.Report("rehlds", 1024, 1024, "Downloaded")
	progress.Report("rehlds", 1024, 1024, "Installed")
	progress.Report("reapi", 1024, 1024, "Downloaded")
	progress.Report("reapi", 1024, 1024, "Installing...")
	progress.Report("reapi", 1024, 1024, "Installed")
	progress.Finish()

	if progress.total != 2 || len(progress.completed) != 2 {
		t.Fatalf("completed = %d/%d, want 2/2", len(progress.completed), progress.total)
	}
	if strings.Contains(output.String(), "\n") {
		t.Errorf("progress must remain one live terminal line, got %q", output.String())
	}
	if !strings.Contains(output.String(), "Installed 2 archives") {
		t.Errorf("progress missing completion status: %q", output.String())
	}
}

func TestPrintDownloadSummary(t *testing.T) {
	results := []download.Result{{
		Component: entity.Component{ID: "amxmodx", Name: "AMX Mod X"},
		Archives: []download.ArchiveResult{{
			Source:    entity.ComponentSource{OS: entity.OSLinux, Variant: "base"},
			Artifact:  entity.Artifact{Version: "1.10.0", Size: 1536},
			SavedPath: "rehlds_output/amxmodx.zip",
		}},
	}}
	var output bytes.Buffer
	printDownloadSummary(&output, results, time.Second, "rehlds_output")

	got := output.String()
	for _, want := range []string{"Download complete", "AMX Mod X (linux:base)", "1.10.0", "1 archive installed", "1.5 KB", "rehlds_output/dist"} {
		if !strings.Contains(got, want) {
			t.Errorf("summary missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "amxmodx.zip") {
		t.Errorf("summary must not advertise a removed archive:\n%s", got)
	}
}

func TestParseTargetOS(t *testing.T) {
	cases := []struct {
		raw     string
		want    entity.OS
		wantErr bool
	}{
		{"", "", false},
		{"   ", "", false},
		{"linux", entity.OSLinux, false},
		{"LINUX", entity.OSLinux, false},
		{"win32", entity.OSWin32, false},
		{"win32", entity.OSWin32, false},
		{"windows", entity.OSWin32, false},
		{"darwin", "", true},
		{"all", "", true},
	}
	for _, tc := range cases {
		got, err := parseTargetOS(tc.raw)
		if (err != nil) != tc.wantErr {
			t.Errorf("parseTargetOS(%q) error = %v, wantErr %v", tc.raw, err, tc.wantErr)
			continue
		}
		if err == nil && got != tc.want {
			t.Errorf("parseTargetOS(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestParseTargetGame(t *testing.T) {
	games := []entity.Game{
		{ID: "cstrike", Name: "Counter-Strike 1.6"},
		{ID: "valve", Name: "Half-Life", Dir: "valve"},
	}
	cases := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{"", "", false},
		{"  ", "", false},
		{"cstrike", "cstrike", false},
		{"valve", "valve", false},
		{"quake", "", true},
	}
	for _, tc := range cases {
		got, err := parseTargetGame(tc.raw, games)
		if (err != nil) != tc.wantErr {
			t.Errorf("parseTargetGame(%q) error = %v, wantErr %v", tc.raw, err, tc.wantErr)
			continue
		}
		if err == nil && got.ID != tc.want {
			t.Errorf("parseTargetGame(%q).ID = %q, want %q", tc.raw, got.ID, tc.want)
		}
	}
}

func TestNewRootCommandFlags(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int { return 0 })
	if err := cmd.Flags().Parse([]string{
		"--all",
		"--component", "rehlds,reapi",
		"--os", "linux",
		"--game", "cstrike",
		"--output", "/tmp/out",
		"--preserve-archives",
		"--export-components",
		"--refresh",
		"--cache-ttl", "30m",
		"--rate-limit", "500k",
		"--log-level", "debug",
		"--catalog", "./catalogs/csdm.yaml",
		"--catalog", "https://example.org/re-deathmatch/components.yaml",
	}); err != nil {
		t.Fatalf("parse flags: %v", err)
	}

	wantBool := map[string]bool{"all": true, "preserve-archives": true, "export-components": true, "refresh": true}
	for name, want := range wantBool {
		got, err := cmd.Flags().GetBool(name)
		if err != nil {
			t.Fatalf("GetBool(%q): %v", name, err)
		}
		if got != want {
			t.Errorf("flag %s = %v, want %v", name, got, want)
		}
	}

	wantString := map[string]string{
		"component":  "rehlds,reapi",
		"os":         "linux",
		"game":       "cstrike",
		"output":     "/tmp/out",
		"rate-limit": "500k",
		"log-level":  "debug",
	}
	for name, want := range wantString {
		got, err := cmd.Flags().GetString(name)
		if err != nil {
			t.Fatalf("GetString(%q): %v", name, err)
		}
		if got != want {
			t.Errorf("flag %s = %q, want %q", name, got, want)
		}
	}

	ttl, err := cmd.Flags().GetDuration("cache-ttl")
	if err != nil {
		t.Fatalf("GetDuration: %v", err)
	}
	if ttl.String() != "30m0s" {
		t.Errorf("cache-ttl = %s, want 30m0s", ttl)
	}

	catalogs, err := cmd.Flags().GetStringArray("catalog")
	if err != nil {
		t.Fatalf("GetStringArray(catalog): %v", err)
	}
	if len(catalogs) != 2 || catalogs[0] != "./catalogs/csdm.yaml" || catalogs[1] != "https://example.org/re-deathmatch/components.yaml" {
		t.Errorf("catalog = %v, want the two repeatable sources", catalogs)
	}
}

func TestRunListWithAdditionalCatalogShowsQualifiedIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "csdm.yaml")
	contents := `catalog:
  id: csdm
  name: CSDM
components:
  - id: csdm_mod
    name: CSDM
    sources:
      - url: https://example.com/csdm.zip
`
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write catalog: %v", err)
	}

	application, err := app.New(app.Options{Catalogs: []string{path}})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}

	var code int
	cmd := NewRootCommand(func(c *cobra.Command, _ []string) int {
		code = Run(context.Background(), application, c)
		return code
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--list"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if code != 0 {
		t.Errorf("--list exit code = %d, want 0", code)
	}
	for _, want := range []string{"rehlds", "csdm:csdm_mod"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("--list output missing %q:\n%s", want, buf.String())
		}
	}
}

func TestHelpDoesNotRun(t *testing.T) {
	called := false
	cmd := NewRootCommand(func(*cobra.Command, []string) int {
		called = true
		return 0
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--help"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("--help should not error, got %v", err)
	}
	if called {
		t.Fatal("runner must not run for --help")
	}
	if !strings.Contains(buf.String(), "Usage:") {
		t.Errorf("help output missing Usage section:\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), "--component") {
		t.Errorf("help output missing --component flag:\n%s", buf.String())
	}
}

func TestVersionCommand(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int {
		t.Fatal("runner must not run for the version command")
		return 0
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"version"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("version command should not error, got %v", err)
	}
	for _, want := range []string{"ReHLDS Downloader", "version", Version} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("version output missing %q: %q", want, buf.String())
		}
	}
}

func TestHelpQuestionFlag(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int {
		t.Fatal("runner must not run for -?")
		return 0
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"-?"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("-? should not error, got %v", err)
	}
	if !strings.Contains(buf.String(), "Usage:") {
		t.Errorf("-? output missing Usage section:\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), "-?, --help") {
		t.Errorf("-? help output missing the -?, --help flag line:\n%s", buf.String())
	}
	if strings.Contains(buf.String(), "-h, --help") {
		t.Errorf("-? help output must not contain the old -h shorthand:\n%s", buf.String())
	}
}

func TestVersionFlag(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int {
		t.Fatal("runner must not run for --version")
		return 0
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--version"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("--version should not error, got %v", err)
	}
	if !strings.Contains(buf.String(), Version) {
		t.Errorf("--version output missing %q: %q", Version, buf.String())
	}
}

func TestUnknownFlagReportsUsageError(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int {
		t.Fatal("runner must not run for an unknown flag")
		return 0
	})
	var errBuf bytes.Buffer
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"--bogus"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected an error for an unknown flag")
	}
	if !strings.Contains(errBuf.String(), "unknown flag") {
		t.Errorf("stderr missing unknown flag message: %q", errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "--help") {
		t.Errorf("stderr missing usage hint: %q", errBuf.String())
	}
}

func TestPositionalArgsRejected(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int {
		t.Fatal("runner must not run with positional args")
		return 0
	})
	var errBuf bytes.Buffer
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"all"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected an error for positional args")
	}
	if !strings.Contains(errBuf.String(), "unknown command") {
		t.Errorf("stderr missing unknown command message: %q", errBuf.String())
	}
}

func TestRunExitCodePropagates(t *testing.T) {
	cmd := NewRootCommand(func(*cobra.Command, []string) int { return 7 })
	cmd.SetArgs([]string{"--all"})

	err := cmd.Execute()
	var exitErr *ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if exitErr.Code != 7 {
		t.Errorf("exit code = %d, want 7", exitErr.Code)
	}
}

func TestRunList(t *testing.T) {
	application, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}

	var code int
	cmd := NewRootCommand(func(c *cobra.Command, _ []string) int {
		code = Run(context.Background(), application, c)
		return code
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--list"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if code != 0 {
		t.Errorf("--list exit code = %d, want 0", code)
	}
	for _, want := range []string{"Available components", "ID", "PLATFORMS", "ARCHIVES", "rehlds", "regamedll", "reapi", "amxmodx", "--component rehlds,reapi"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("--list output missing %q:\n%s", want, buf.String())
		}
	}
}

func TestRunListWithGameFilter(t *testing.T) {
	application, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}

	var code int
	cmd := NewRootCommand(func(c *cobra.Command, _ []string) int {
		code = Run(context.Background(), application, c)
		return code
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--list", "--game", "valve"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if code != 0 {
		t.Errorf("--list exit code = %d, want 0", code)
	}
	// amxmodx declares valve support and survives the filter; the cstrike-only
	// components (rehlds, reapi, ...) are hidden from the table (their names
	// still appear in the hint line, so assert on the table cells).
	if !strings.Contains(buf.String(), "AMX Mod X") {
		t.Errorf("--list --game valve missing amxmodx:\n%s", buf.String())
	}
	for _, hidden := range []string{"ReHLDS", "ReAPI", "ReGameDLL", "Metamod-R", "ReUnion", "ReSemiclip", "ReChecker"} {
		if strings.Contains(buf.String(), hidden) {
			t.Errorf("--list --game valve must not show %q:\n%s", hidden, buf.String())
		}
	}
}

func TestRunRejectsUnknownGame(t *testing.T) {
	application, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}

	var code int
	cmd := NewRootCommand(func(c *cobra.Command, _ []string) int {
		code = Run(context.Background(), application, c)
		return code
	})
	var errBuf bytes.Buffer
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"--all", "--game", "quake"})

	err = cmd.Execute()
	var exitErr *ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if exitErr.Code != 2 {
		t.Errorf("exit code = %d, want 2", exitErr.Code)
	}
	if !strings.Contains(errBuf.String(), "unknown game") {
		t.Errorf("stderr missing unknown game message: %q", errBuf.String())
	}
}

func TestRunRejectsIncompatibleComponentForGame(t *testing.T) {
	application, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}

	var code int
	cmd := NewRootCommand(func(c *cobra.Command, _ []string) int {
		code = Run(context.Background(), application, c)
		return code
	})
	var errBuf bytes.Buffer
	cmd.SetErr(&errBuf)
	// rehlds declares games: [cstrike] only, so an explicit Half-Life request
	// must fail before any download.
	cmd.SetArgs([]string{"--component", "rehlds", "--game", "valve"})

	err = cmd.Execute()
	var exitErr *ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if exitErr.Code != 1 {
		t.Errorf("exit code = %d, want 1", exitErr.Code)
	}
	if !strings.Contains(errBuf.String(), "does not support game") {
		t.Errorf("stderr missing incompatibility message: %q", errBuf.String())
	}
}

func TestComponentPlatforms(t *testing.T) {
	got := componentPlatforms([]entity.OS{entity.OSLinux, entity.OSWin32})
	if got != "Linux, Windows" {
		t.Errorf("componentPlatforms() = %q, want Linux, Windows", got)
	}
}

func TestParseComponentRequirements(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    []componentRequirement
		wantErr bool
	}{
		{
			name: "bare ids",
			raw:  "rehlds,reapi",
			want: []componentRequirement{{id: "rehlds"}, {id: "reapi"}},
		},
		{
			name: "single version pin",
			raw:  "rehlds@3.8.1.0",
			want: []componentRequirement{{id: "rehlds", version: "3.8.1.0"}},
		},
		{
			name: "mixed pinned and unpinned",
			raw:  "rehlds@3.8.1.0,reapi",
			want: []componentRequirement{{id: "rehlds", version: "3.8.1.0"}, {id: "reapi"}},
		},
		{
			name: "whitespace around separator",
			raw:  " rehlds @ 3.8.1.0 , metamod_r ",
			want: []componentRequirement{{id: "rehlds", version: "3.8.1.0"}, {id: "metamod_r"}},
		},
		{
			name: "catalog-qualified id pin",
			raw:  "csdm:csdm_mod@1.0.0",
			want: []componentRequirement{{id: "csdm:csdm_mod", version: "1.0.0"}},
		},
		{
			name: "blank entries skipped",
			raw:  "rehlds,,reapi,",
			want: []componentRequirement{{id: "rehlds"}, {id: "reapi"}},
		},
		{
			name:    "empty version rejected",
			raw:     "rehlds@",
			wantErr: true,
		},
		{
			name:    "empty id rejected",
			raw:     "@3.8.1.0",
			wantErr: true,
		},
		{
			name:    "multiple at signs rejected",
			raw:     "rehlds@1.0@2.0",
			wantErr: true,
		},
		{
			name: "empty input yields no requirements",
			raw:  "",
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseComponentRequirements(tc.raw)
			if (err != nil) != tc.wantErr {
				t.Fatalf("parseComponentRequirements(%q) error = %v, wantErr %v", tc.raw, err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if len(got) != len(tc.want) {
				t.Fatalf("parseComponentRequirements(%q) = %+v, want %+v", tc.raw, got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("parseComponentRequirements(%q)[%d] = %+v, want %+v", tc.raw, i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestHasExplicitVersion(t *testing.T) {
	cases := []struct {
		name string
		rs   []componentRequirement
		want bool
	}{
		{"no requirements", nil, false},
		{"all unpinned", []componentRequirement{{id: "rehlds"}, {id: "reapi"}}, false},
		{"one pinned", []componentRequirement{{id: "rehlds", version: "3.8.1.0"}, {id: "reapi"}}, true},
	}
	for _, tc := range cases {
		if got := hasExplicitVersion(tc.rs); got != tc.want {
			t.Errorf("hasExplicitVersion(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// versionsCatalogPath writes a temporary secondary catalog whose components
// declare version metadata, so the CLI resolver path can be exercised without
// network access.
func versionsCatalogPath(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "versions.yaml")
	contents := `catalog:
  id: v
  name: Versions
components:
  - id: mod
    name: Mod
    games: ["cstrike"]
    sources:
      - url: https://example.com/mod.zip
    versions:
      - version: "1.0.0"
      - version: "2.0.0"
        dependencies:
          - id: v:dep
      - version: "1.5.0"
        yanked: true
        yanked_reason: broken
  - id: dep
    name: Dep
    sources:
      - url: https://example.com/dep.zip
    versions:
      - version: "0.1.0"
`
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write versions catalog: %v", err)
	}
	return path
}

func newVersionsApp(t *testing.T) *app.Application {
	t.Helper()
	application, err := app.New(app.Options{Catalogs: []string{versionsCatalogPath(t)}})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	return application
}

func TestResolveComponentsLegacyAndPinned(t *testing.T) {
	application := newVersionsApp(t)

	// Unpinned selection keeps the legacy latest-only component list.
	sel, err := resolveComponents(application, false, "v:mod,v:dep", entity.Game{})
	if err != nil {
		t.Fatalf("resolveComponents(unpinned): %v", err)
	}
	if len(sel.requirements) != 0 || len(sel.components) != 2 {
		t.Errorf("unpinned selection = %d components / %d requirements, want 2/0", len(sel.components), len(sel.requirements))
	}

	// A pinned selection carries requirements for the shared resolver.
	sel, err = resolveComponents(application, false, "v:mod@1.0.0,v:dep", entity.Game{})
	if err != nil {
		t.Fatalf("resolveComponents(pinned): %v", err)
	}
	if len(sel.components) != 0 || len(sel.requirements) != 2 {
		t.Errorf("pinned selection = %d components / %d requirements, want 0/2", len(sel.components), len(sel.requirements))
	}
	if sel.requirements[0] != (entity.VersionRequirement{ID: "v:mod", Version: "1.0.0"}) {
		t.Errorf("requirement[0] = %+v, want v:mod@1.0.0", sel.requirements[0])
	}
	if sel.requirements[1] != (entity.VersionRequirement{ID: "v:dep"}) {
		t.Errorf("requirement[1] = %+v, want unpinned v:dep", sel.requirements[1])
	}
}

func TestResolvePinnedSelection(t *testing.T) {
	application := newVersionsApp(t)
	ctx := context.Background()

	// A pinned version without dependencies resolves alone.
	components, err := resolvePinnedSelection(ctx, application, []entity.VersionRequirement{{ID: "v:mod", Version: "1.0.0"}}, "", entity.Game{})
	if err != nil {
		t.Fatalf("resolvePinnedSelection(1.0.0): %v", err)
	}
	if len(components) != 1 || components[0].ID != "v:mod" {
		t.Errorf("resolved components = %v, want [v:mod]", componentIDs(components))
	}

	// A version with a required dependency pulls it in, dependencies first.
	components, err = resolvePinnedSelection(ctx, application, []entity.VersionRequirement{{ID: "v:mod", Version: "2.0.0"}}, "", entity.Game{})
	if err != nil {
		t.Fatalf("resolvePinnedSelection(2.0.0): %v", err)
	}
	if len(components) != 2 || components[0].ID != "v:dep" || components[1].ID != "v:mod" {
		t.Errorf("resolved components = %v, want [v:dep v:mod]", componentIDs(components))
	}
}

func TestResolvePinnedSelectionFailures(t *testing.T) {
	application := newVersionsApp(t)
	ctx := context.Background()

	cases := []struct {
		name    string
		req     entity.VersionRequirement
		wantErr string
	}{
		{"unknown version", entity.VersionRequirement{ID: "v:mod", Version: "9.9.9"}, "version is not declared"},
		{"yanked version", entity.VersionRequirement{ID: "v:mod", Version: "1.5.0"}, "version is yanked"},
		{"unknown component", entity.VersionRequirement{ID: "v:nope", Version: "1.0.0"}, "unknown component"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resolvePinnedSelection(ctx, application, []entity.VersionRequirement{tc.req}, "", entity.Game{})
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error %q missing %q", err.Error(), tc.wantErr)
			}
		})
	}
}

// runCLIForTest executes the root command with a wired application and returns
// the process exit code plus everything written to stderr.
func runCLIForTest(t *testing.T, application *app.Application, args []string) (int, string) {
	t.Helper()
	var code int
	cmd := NewRootCommand(func(c *cobra.Command, _ []string) int {
		code = Run(context.Background(), application, c)
		return code
	})
	var errBuf bytes.Buffer
	cmd.SetErr(&errBuf)
	cmd.SetArgs(args)

	err := cmd.Execute()
	var exitErr *ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if exitErr.Code != code {
		t.Errorf("ExitError code %d != runner code %d", exitErr.Code, code)
	}
	return code, errBuf.String()
}

func TestRunRejectsPinnedUnknownVersion(t *testing.T) {
	code, errOut := runCLIForTest(t, newVersionsApp(t), []string{"--component", "v:mod@9.9.9"})
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut, "version is not declared") {
		t.Errorf("stderr missing version message: %q", errOut)
	}
}

func TestRunRejectsPinnedYankedVersion(t *testing.T) {
	code, errOut := runCLIForTest(t, newVersionsApp(t), []string{"--component", "v:mod@1.5.0"})
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut, "version is yanked") {
		t.Errorf("stderr missing yanked message: %q", errOut)
	}
}

func TestRunRejectsMalformedVersion(t *testing.T) {
	code, errOut := runCLIForTest(t, newVersionsApp(t), []string{"--component", "v:mod@"})
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut, "empty version") {
		t.Errorf("stderr missing malformed version message: %q", errOut)
	}
}

func TestRunRejectsPinnedUnknownComponent(t *testing.T) {
	code, errOut := runCLIForTest(t, newVersionsApp(t), []string{"--component", "v:nope@1.0.0"})
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut, "unknown component") {
		t.Errorf("stderr missing unknown component message: %q", errOut)
	}
}

func TestRunRejectsPinnedIncompatibleGame(t *testing.T) {
	// v:mod declares games: [cstrike] only, so an explicit valve pin must fail
	// before any download.
	code, errOut := runCLIForTest(t, newVersionsApp(t), []string{"--component", "v:mod@1.0.0", "--game", "valve"})
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut, "not compatible") {
		t.Errorf("stderr missing incompatibility message: %q", errOut)
	}
}

func componentIDs(components []entity.Component) []string {
	out := make([]string, 0, len(components))
	for _, c := range components {
		out = append(out, c.ID)
	}
	return out
}

func TestRunRequiresAllOrComponent(t *testing.T) {
	application, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}

	var code int
	cmd := NewRootCommand(func(c *cobra.Command, _ []string) int {
		code = Run(context.Background(), application, c)
		return code
	})
	var errBuf bytes.Buffer
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"--os", "linux"})

	err = cmd.Execute()
	var exitErr *ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("expected ExitError, got %v", err)
	}
	if exitErr.Code != 1 {
		t.Errorf("exit code = %d, want 1", exitErr.Code)
	}
	if !strings.Contains(errBuf.String(), "--all or --component") {
		t.Errorf("stderr missing usage hint: %q", errBuf.String())
	}
}
