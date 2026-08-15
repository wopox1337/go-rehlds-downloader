package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewCatalogLoadsEmbeddedCatalog(t *testing.T) {
	catalog, err := NewCatalog()
	if err != nil {
		t.Fatalf("expected embedded catalog to load, got error: %v", err)
	}

	components := catalog.List()
	if len(components) == 0 {
		t.Fatal("expected embedded catalog to contain components")
	}
	if components[0].ID != "rehlds" {
		t.Fatalf("expected first embedded component id to be rehlds, got %q", components[0].ID)
	}
}

func TestNewCatalogRejectsDownloadPath(t *testing.T) {
	catalog, err := newCatalog([]byte("components:\n  - id: custom\n    name: Custom\n    sources:\n      - url: https://example.com/archive.zip\n    download_path: ./custom_output\n"))
	if err == nil {
		t.Fatal("expected an error for superseded download_path")
	}
	if !strings.Contains(err.Error(), "download_path") {
		t.Errorf("error must point to the download_path migration, got %q", err)
	}

	if catalog != nil {
		t.Fatal("no catalog must be returned on a legacy config")
	}
}

func TestNewCatalogParsesSourceKind(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    sources:
      - kind: github
        url: https://github.com/owner/repo
      - url: https://example.com/archive.zip
`))
	if err != nil {
		t.Fatalf("newCatalog: %v", err)
	}

	component, ok := catalog.FindByID("custom")
	if !ok {
		t.Fatal("expected custom component")
	}
	if len(component.Sources) != 2 {
		t.Fatalf("sources = %d, want 2", len(component.Sources))
	}
	if got := component.Sources[0].Kind; got != "github" {
		t.Errorf("sources[0].Kind = %q, want github", got)
	}
	if got := component.Sources[1].Kind; got != "" {
		t.Errorf("sources[1].Kind = %q, want empty (untyped)", got)
	}
}

func TestEmbeddedCatalogDeclaresKinds(t *testing.T) {
	catalog, err := NewCatalog()
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	for _, comp := range catalog.List() {
		for _, src := range comp.Sources {
			if src.Kind == "" {
				t.Errorf("component %s source %s has no kind", comp.ID, src.URL)
			}
		}
	}
}

func TestExportEmbeddedCatalogTo(t *testing.T) {
	path := filepath.Join(t.TempDir(), externalCatalogFilename)
	if err := exportEmbeddedCatalogTo(path); err != nil {
		t.Fatalf("exportEmbeddedCatalogTo: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read exported catalog: %v", err)
	}
	if string(got) != string(componentsYAML) {
		t.Error("exported catalog does not match embedded catalog")
	}

	err = exportEmbeddedCatalogTo(path)
	if err == nil {
		t.Fatal("expected existing catalog export to fail")
	}
	if errors.Is(err, os.ErrExist) {
		t.Fatal("expected a descriptive error, not the raw os.ErrExist")
	}
}

func TestNewCatalogParsesInstallPlan(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
    install_plan:
      - op: extract
        from: addons/*.so
        to: "{{ .GameDir }}/addons/"
      - op: patch
        file: "{{ .GameDir }}/plugins.ini"
        action: append_unique
        value: linux addons/custom.so
`))
	if err != nil {
		t.Fatalf("newCatalog: %v", err)
	}

	component, ok := catalog.FindByID("custom")
	if !ok {
		t.Fatal("expected custom component")
	}
	ops := component.InstallPlan
	if len(ops) != 2 {
		t.Fatalf("install_plan ops = %d, want 2", len(ops))
	}
	if ops[0].Kind != "extract" || ops[0].From != "addons/*.so" {
		t.Errorf("ops[0] = %+v, want extract op", ops[0])
	}
	if ops[1].Kind != "patch" || ops[1].Action != "append_unique" {
		t.Errorf("ops[1] = %+v, want append_unique patch", ops[1])
	}
}

func TestNewCatalogRejectsLegacyInstallFields(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
    install_mappings:
      - from: addons/*.so
        to: addons/
`))
	if err == nil {
		t.Fatal("expected an error for superseded install_mappings")
	}
	if !strings.Contains(err.Error(), "install_plan") {
		t.Errorf("error must point to the install_plan migration, got %q", err)
	}

	if catalog != nil {
		t.Fatal("no catalog must be returned on a legacy config")
	}
}

func TestNewCatalogRejectsInvalidInstallPlan(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
    install_plan:
      - op: rmrf
        path: /
`))
	if err == nil {
		t.Fatal("expected an error for an invalid install_plan")
	}
	if !strings.Contains(err.Error(), "custom") || !strings.Contains(err.Error(), "unknown install op") {
		t.Errorf("error must name the component and the bad op, got %q", err)
	}

	if catalog != nil {
		t.Fatal("no catalog must be returned on an invalid plan")
	}
}

func TestEmbeddedCatalogPlansAreValid(t *testing.T) {
	catalog, err := NewCatalog()
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	for _, comp := range catalog.List() {
		if err := comp.InstallPlan.Validate(); err != nil {
			t.Errorf("component %s: invalid install_plan: %v", comp.ID, err)
		}
	}
}
