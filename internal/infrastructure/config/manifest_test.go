package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

func TestParseManifestValid(t *testing.T) {
	m, err := ParseManifest([]byte(`schema_version: 1
game: cstrike
platform: linux
profile: csdm
components:
  - rehlds
  - id: regamedll
    version: "5.28.0.756"
  - id: amxmodx
    constraint: "^1.10.0"
`))
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	if m.SchemaVersion != 1 || m.Game != "cstrike" || m.Platform != entity.OSLinux || m.Profile != "csdm" {
		t.Errorf("manifest = %+v, want the declared fields", m)
	}
	if len(m.Components) != 3 {
		t.Fatalf("components = %d, want 3", len(m.Components))
	}
	if m.Components[0].ID != "rehlds" || m.Components[1].Version != "5.28.0.756" || m.Components[2].Constraint != "^1.10.0" {
		t.Errorf("components = %+v, want shorthand, pinned and constrained entries", m.Components)
	}
}

func TestParseManifestMinimal(t *testing.T) {
	m, err := ParseManifest([]byte("schema_version: 1\ncomponents:\n  - rehlds\n  - regamedll@5.26.2.712\n"))
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	target := m.Target()
	if target.Game.ID != "" || target.Platform != "" {
		t.Errorf("target = %+v, want no constraints", target)
	}
	if len(m.Components) != 2 {
		t.Fatalf("components = %d, want 2", len(m.Components))
	}
	if m.Components[1].ID != "regamedll" || m.Components[1].Version != "5.26.2.712" {
		t.Errorf("pinned scalar = %+v, want id/version split", m.Components[1])
	}
}

func TestParseManifestInvalid(t *testing.T) {
	tests := []struct {
		name    string
		doc     string
		wantErr string
	}{
		{
			name:    "empty document",
			doc:     "",
			wantErr: "document is empty",
		},
		{
			name:    "missing schema_version",
			doc:     "components:\n  - rehlds\n",
			wantErr: `missing schema_version; add "schema_version: 1"`,
		},
		{
			name:    "unsupported schema_version",
			doc:     "schema_version: 2\ncomponents:\n  - rehlds\n",
			wantErr: "this build supports 1",
		},
		{
			name:    "unknown field (typo)",
			doc:     "schema_version: 1\nverison: typo\ncomponents:\n  - rehlds\n",
			wantErr: "field verison not found",
		},
		{
			name:    "selects nothing",
			doc:     "schema_version: 1\ngame: cstrike\n",
			wantErr: "manifest selects nothing",
		},
		{
			name:    "bad platform",
			doc:     "schema_version: 1\nplatform: darwin\ncomponents:\n  - rehlds\n",
			wantErr: `unknown platform "darwin"`,
		},
		{
			name:    "duplicate components",
			doc:     "schema_version: 1\ncomponents:\n  - rehlds\n  - rehlds\n",
			wantErr: `duplicate component "rehlds"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseManifest([]byte(tt.doc))
			if err == nil {
				t.Fatal("expected an error")
			}
			if !errors.Is(err, entity.ErrInvalidManifest) {
				t.Errorf("err must wrap ErrInvalidManifest, got %v", err)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q must contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadManifestIOErrorsAreNotInvalidManifests(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "missing.yaml")

	_, err := LoadManifest(path)
	if err == nil {
		t.Fatal("expected an error for a missing file")
	}
	if errors.Is(err, entity.ErrInvalidManifest) {
		t.Errorf("an IO failure must not be classified as an invalid manifest, got %v", err)
	}

	bad := filepath.Join(dir, "bad.yaml")
	if werr := os.WriteFile(bad, []byte("schema_version: 9\n"), 0o644); werr != nil {
		t.Fatalf("write bad manifest: %v", werr)
	}
	_, err = LoadManifest(bad)
	if !errors.Is(err, entity.ErrInvalidManifest) {
		t.Errorf("a bad document must wrap ErrInvalidManifest, got %v", err)
	}
	if !strings.Contains(err.Error(), bad) {
		t.Errorf("error %q must name the manifest path", err)
	}
}

func TestManifestLoaderImplementsPort(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	doc := "schema_version: 1\nprofile: csdm\n"
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	var loader port.ManifestLoader = NewManifestLoader()
	m, err := loader.LoadManifest(path)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	if m.Profile != "csdm" {
		t.Errorf("profile = %q, want csdm", m.Profile)
	}
}
