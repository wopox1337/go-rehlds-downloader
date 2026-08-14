package config

import (
	"errors"
	"os"
	"path/filepath"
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

func TestNewCatalogParsesProvidedYAML(t *testing.T) {
	catalog, err := newCatalog([]byte("components:\n  - id: custom\n    name: Custom\n    sources:\n      - url: https://example.com/archive.zip\n    download_path: ./custom_output\n"))
	if err != nil {
		t.Fatalf("newCatalog: %v", err)
	}

	component, ok := catalog.FindByID("custom")
	if !ok {
		t.Fatal("expected custom component")
	}
	if component.DownloadPath != "./custom_output" {
		t.Errorf("download path = %q, want ./custom_output", component.DownloadPath)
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
