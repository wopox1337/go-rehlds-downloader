package cli

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// fakeManifestLoader is a scripted port.ManifestLoader for command tests.
type fakeManifestLoader struct {
	m   entity.Manifest
	err error
}

func (f fakeManifestLoader) LoadManifest(string) (entity.Manifest, error) {
	return f.m, f.err
}

func (f fakeManifestLoader) ParseManifest([]byte) (entity.Manifest, error) {
	return f.m, f.err
}

func runManifestValidate(t *testing.T, loader port.ManifestLoader, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := NewRootCommand(func(*cobra.Command, []string) int { return 0 }, WithManifests(loader))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"manifest", "validate"}, args...))
	err := root.Execute()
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

func validTestManifest() entity.Manifest {
	return entity.Manifest{
		SchemaVersion: 1,
		Game:          "cstrike",
		Platform:      entity.OSLinux,
		Profile:       "csdm",
		Components: []entity.ComponentRequirement{
			{ID: "rehlds", Version: "3.14.0.857"},
			{ID: "amxmodx", Constraint: "^1.10.0"},
			{ID: "metamod_r"},
		},
	}
}

func TestManifestValidateValidTextOutput(t *testing.T) {
	code, out, errOut := runManifestValidate(t, fakeManifestLoader{m: validTestManifest()}, "server.yaml")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, errOut)
	}
	for _, want := range []string{
		"server.yaml: valid",
		"schema:   v1",
		"game:     cstrike",
		"platform: linux",
		"profile:  csdm",
		"- rehlds @3.14.0.857 (pin)",
		"- amxmodx ^1.10.0 (constraint)",
		"- metamod_r (latest)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestManifestValidateJSONOutput(t *testing.T) {
	code, out, _ := runManifestValidate(t, fakeManifestLoader{m: validTestManifest()}, "--json", "server.yaml")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, want := range []string{
		`"path": "server.yaml"`,
		`"valid": true`,
		`"schema_version": 1`,
		`"game": "cstrike"`,
		`"platform": "linux"`,
		`"profile": "csdm"`,
		`"id": "rehlds"`,
		`"version": "3.14.0.857"`,
		`"constraint": "^1.10.0"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("json output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, `"error"`) {
		t.Errorf("valid result must not carry an error field:\n%s", out)
	}
}

func TestManifestValidateInvalidDocumentExits2(t *testing.T) {
	loader := fakeManifestLoader{err: fmt.Errorf("wrapped: %w: bad stuff", entity.ErrInvalidManifest)}

	code, out, errOut := runManifestValidate(t, loader, "server.yaml")
	if code != 2 {
		t.Errorf("exit = %d, want 2 for ErrInvalidManifest", code)
	}
	if !strings.Contains(errOut, "invalid") || out != "" {
		t.Errorf("human mode must report on stderr, got stdout=%q stderr=%q", out, errOut)
	}

	code, out, _ = runManifestValidate(t, loader, "--json", "server.yaml")
	if code != 2 {
		t.Errorf("json exit = %d, want 2", code)
	}
	if !strings.Contains(out, `"valid": false`) || !strings.Contains(out, `"error": "wrapped: invalid manifest: bad stuff"`) {
		t.Errorf("json result must be machine-readable:\n%s", out)
	}
}

func TestManifestValidateIOErrorExits1(t *testing.T) {
	loader := fakeManifestLoader{err: errors.New("read manifest: permission denied")}
	code, _, errOut := runManifestValidate(t, loader, "server.yaml")
	if code != 1 {
		t.Errorf("exit = %d, want 1 for IO failure", code)
	}
	if !strings.Contains(errOut, "permission denied") {
		t.Errorf("error must be reported, got %q", errOut)
	}
}

func TestManifestValidateRequiresExactlyOnePath(t *testing.T) {
	loader := fakeManifestLoader{}
	if code, _, _ := runManifestValidate(t, loader); code == 0 {
		t.Error("missing path must not succeed")
	}
	if code, _, _ := runManifestValidate(t, loader, "a.yaml", "b.yaml"); code == 0 {
		t.Error("two paths must not succeed")
	}
}

// TestManifestValidateIsStructuralOnly pins the offline contract: validation
// never resolves games, profiles, components or providers against a catalog
// and never touches the network — resolution belongs to later workflow steps.
// A structurally valid document referencing unknown ids passes with exit 0.
func TestManifestValidateIsStructuralOnly(t *testing.T) {
	doc := entity.Manifest{
		SchemaVersion: entity.ManifestSchemaVersion,
		Game:          "quake",         // not in any catalog
		Profile:       "no_such_stack", // not in any catalog
		Components: []entity.ComponentRequirement{
			{ID: "totally_unknown_component"},
			{ID: "another_one", Version: "9.9.9"},
		},
	}
	code, out, errOut := runManifestValidate(t, fakeManifestLoader{m: doc}, "server.yaml")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 for structurally valid manifest (stderr: %s)", code, errOut)
	}
	if !strings.Contains(out, "server.yaml: valid") {
		t.Errorf("output must report validity, got %q", out)
	}
}
