package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

const sampleSecondaryCatalog = `catalog:
  id: csdm
  name: CSDM
  version: "1.0"
  description: Counter-Strike Deathmatch components
components:
  - id: csdm_mod
    name: CSDM
    sources:
      - url: https://example.com/csdm.zip
    download_path: ./csdm_output
`

const sampleSecondaryCatalogNoID = `components:
  - id: csdm_mod
    name: CSDM
    sources:
      - url: https://example.com/csdm.zip
`

func writeTempCatalog(t *testing.T, name, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write temp catalog: %v", err)
	}
	return path
}

func TestLoadCatalogsComposesLocalCatalogs(t *testing.T) {
	path := writeTempCatalog(t, "csdm.yaml", sampleSecondaryCatalog)

	catalog, err := LoadCatalogs([]string{path}, 0, false)
	if err != nil {
		t.Fatalf("LoadCatalogs: %v", err)
	}

	components := catalog.List()
	if len(components) == 0 {
		t.Fatal("expected composed components")
	}
	// The embedded catalog is the primary: its components keep bare IDs.
	if components[0].ID != "rehlds" {
		t.Errorf("primary component[0].ID = %q, want bare %q", components[0].ID, "rehlds")
	}
	// The explicit catalog is qualified by its declared id.
	var csdm entity.Component
	found := false
	for _, c := range components {
		if c.ID == "csdm:csdm_mod" {
			csdm = c
			found = true
		}
	}
	if !found {
		t.Fatalf("expected qualified component csdm:csdm_mod, got %+v", components)
	}
	if csdm.CatalogID != "csdm" {
		t.Errorf("CatalogID = %q, want csdm", csdm.CatalogID)
	}
	if csdm.DownloadPath != "./csdm_output" {
		t.Errorf("DownloadPath = %q, want ./csdm_output", csdm.DownloadPath)
	}

	byID, ok := catalog.FindByID("csdm:csdm_mod")
	if !ok {
		t.Fatal("FindByID must resolve the qualified id")
	}
	if byID.ID != "csdm:csdm_mod" {
		t.Errorf("FindByID id = %q, want csdm:csdm_mod", byID.ID)
	}

	// Provenance lists default + explicit catalogs in composition order.
	catalogs := catalog.Catalogs()
	if len(catalogs) != 2 {
		t.Fatalf("catalogs = %d, want 2", len(catalogs))
	}
	if catalogs[0].SourceKind != entity.CatalogSourceEmbedded {
		t.Errorf("catalogs[0].SourceKind = %q, want embedded", catalogs[0].SourceKind)
	}
	if catalogs[1].ID != "csdm" || catalogs[1].Source != path {
		t.Errorf("catalogs[1] = %+v, want csdm/%s", catalogs[1], path)
	}
}

func TestLoadCatalogsRejectsSecondaryWithoutID(t *testing.T) {
	path := writeTempCatalog(t, "no-id.yaml", sampleSecondaryCatalogNoID)

	_, err := LoadCatalogs([]string{path}, 0, false)
	if !errors.Is(err, entity.ErrMissingCatalogID) {
		t.Fatalf("err = %v, want ErrMissingCatalogID", err)
	}
}

func TestLoadCatalogsRejectsHTTP(t *testing.T) {
	_, err := LoadCatalogs([]string{"http://example.com/components.yaml"}, 0, false)
	if !errors.Is(err, entity.ErrUnsupportedCatalogScheme) {
		t.Fatalf("err = %v, want ErrUnsupportedCatalogScheme", err)
	}
}

func TestLoadCatalogsMissingLocalFile(t *testing.T) {
	_, err := LoadCatalogs([]string{filepath.Join(t.TempDir(), "does-not-exist.yaml")}, 0, false)
	if err == nil || errors.Is(err, entity.ErrInvalidCatalog) {
		t.Fatalf("err = %v, want a file read error, not ErrInvalidCatalog", err)
	}
}

func TestParseCatalogMetadata(t *testing.T) {
	cat, err := parseCatalog([]byte(sampleSecondaryCatalog), "csdm.yaml", entity.CatalogSourceLocal)
	if err != nil {
		t.Fatalf("parseCatalog: %v", err)
	}
	if cat.ID != "csdm" || cat.Name != "CSDM" || cat.Version != "1.0" || cat.Description != "Counter-Strike Deathmatch components" {
		t.Errorf("catalog metadata = %+v", cat)
	}
	if cat.SourceKind != entity.CatalogSourceLocal || cat.Source != "csdm.yaml" {
		t.Errorf("catalog origin = %+v", cat)
	}
	if len(cat.Components) != 1 || cat.Components[0].ID != "csdm_mod" {
		t.Errorf("components = %+v", cat.Components)
	}
}

func TestParseCatalogRejectsInvalidID(t *testing.T) {
	_, err := parseCatalog([]byte(`catalog:
  id: "Bad ID!"
components:
  - id: x
    name: X
    sources:
      - url: https://example.com/x.zip
`), "bad.yaml", entity.CatalogSourceLocal)
	if !errors.Is(err, entity.ErrInvalidCatalog) {
		t.Fatalf("err = %v, want ErrInvalidCatalog", err)
	}
}

func TestParseCatalogRejectsDuplicateLocalIDs(t *testing.T) {
	_, err := parseCatalog([]byte(`components:
  - id: dup
    name: A
    sources:
      - url: https://example.com/a.zip
  - id: dup
    name: B
    sources:
      - url: https://example.com/b.zip
`), "dup.yaml", entity.CatalogSourceLocal)
	if !errors.Is(err, entity.ErrInvalidCatalog) {
		t.Fatalf("err = %v, want ErrInvalidCatalog", err)
	}
	if !strings.Contains(err.Error(), "dup") {
		t.Errorf("error must name the duplicate id, got %q", err)
	}
}

func TestLoadSourceFileScheme(t *testing.T) {
	path := writeTempCatalog(t, "csdm.yaml", sampleSecondaryCatalog)
	cat, err := loadSource("file://"+path, 0, false)
	if err != nil {
		t.Fatalf("loadSource(file://): %v", err)
	}
	if cat.ID != "csdm" || cat.SourceKind != entity.CatalogSourceLocal {
		t.Errorf("catalog = %+v", cat)
	}
}

func TestLoadSourceInvalidScheme(t *testing.T) {
	_, err := loadSource("ftp://example.com/components.yaml", 0, false)
	if !errors.Is(err, entity.ErrUnsupportedCatalogScheme) {
		t.Fatalf("err = %v, want ErrUnsupportedCatalogScheme", err)
	}
}
