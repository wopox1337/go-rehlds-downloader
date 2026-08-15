package entity

import (
	"errors"
	"testing"
)

func TestComposeCatalogsSingleCatalogKeepsBareIDs(t *testing.T) {
	catalogs := []Catalog{{
		ID:         "core",
		Source:     "components.yaml",
		SourceKind: CatalogSourceEmbedded,
		Components: []Component{{ID: "rehlds", Name: "ReHLDS"}},
	}}

	components, err := ComposeCatalogs(catalogs)
	if err != nil {
		t.Fatalf("ComposeCatalogs: %v", err)
	}
	if len(components) != 1 {
		t.Fatalf("components = %d, want 1", len(components))
	}
	if components[0].ID != "rehlds" {
		t.Errorf("primary component id = %q, want bare %q", components[0].ID, "rehlds")
	}
	if components[0].CatalogID != "" {
		t.Errorf("primary component CatalogID = %q, want empty", components[0].CatalogID)
	}
}

func TestComposeCatalogsQualifiesSecondaryIDs(t *testing.T) {
	catalogs := []Catalog{
		{
			Source:     "components.yaml",
			SourceKind: CatalogSourceEmbedded,
			Components: []Component{
				{ID: "rehlds", Name: "ReHLDS"},
				{ID: "regamedll", Name: "ReGameDLL"},
			},
		},
		{
			ID:         "csdm",
			Name:       "CSDM",
			Source:     "https://example.org/csdm.yaml",
			SourceKind: CatalogSourceRemote,
			Components: []Component{
				{ID: "csdm_mod", Name: "CSDM"},
				{ID: "regamedll", Name: "CSDM ReGameDLL"},
			},
		},
	}

	components, err := ComposeCatalogs(catalogs)
	if err != nil {
		t.Fatalf("ComposeCatalogs: %v", err)
	}

	// Order follows catalog order, then declaration order.
	ids := []string{"rehlds", "regamedll", "csdm:csdm_mod", "csdm:regamedll"}
	if len(components) != len(ids) {
		t.Fatalf("components = %d, want %d", len(components), len(ids))
	}
	for i, want := range ids {
		if components[i].ID != want {
			t.Errorf("components[%d].ID = %q, want %q", i, components[i].ID, want)
		}
	}
	if components[3].CatalogID != "csdm" {
		t.Errorf("secondary component CatalogID = %q, want csdm", components[3].CatalogID)
	}
	if got := components[3].QualifiedID(); got != "csdm:regamedll" {
		t.Errorf("QualifiedID = %q, want csdm:regamedll", got)
	}
}

func TestComposeCatalogsNoCatalogs(t *testing.T) {
	_, err := ComposeCatalogs(nil)
	if !errors.Is(err, ErrNoCatalogs) {
		t.Fatalf("err = %v, want ErrNoCatalogs", err)
	}
}

func TestComposeCatalogsMissingSecondaryID(t *testing.T) {
	_, err := ComposeCatalogs([]Catalog{
		{Components: []Component{{ID: "rehlds"}}},
		{Source: "csdm.yaml", Components: []Component{{ID: "csdm_mod"}}},
	})
	if !errors.Is(err, ErrMissingCatalogID) {
		t.Fatalf("err = %v, want ErrMissingCatalogID", err)
	}
}

func TestComposeCatalogsDuplicateCatalogID(t *testing.T) {
	_, err := ComposeCatalogs([]Catalog{
		{Components: []Component{{ID: "rehlds"}}},
		{ID: "csdm", Source: "a.yaml", Components: []Component{{ID: "a"}}},
		{ID: "csdm", Source: "b.yaml", Components: []Component{{ID: "b"}}},
	})
	if !errors.Is(err, ErrDuplicateCatalogID) {
		t.Fatalf("err = %v, want ErrDuplicateCatalogID", err)
	}
}

func TestComposeCatalogsDuplicateComponentID(t *testing.T) {
	// Two secondary catalogs with distinct ids but a shared local id do NOT
	// collide (they are qualified). Only identical effective ids collide.
	_, err := ComposeCatalogs([]Catalog{
		{Components: []Component{{ID: "rehlds"}, {ID: "rehlds"}}},
	})
	if !errors.Is(err, ErrDuplicateComponentID) {
		t.Fatalf("err = %v, want ErrDuplicateComponentID", err)
	}
}

func TestComposeCatalogsEmptyComponentID(t *testing.T) {
	_, err := ComposeCatalogs([]Catalog{
		{Components: []Component{{Name: "nameless"}}},
	})
	if !errors.Is(err, ErrInvalidCatalog) {
		t.Fatalf("err = %v, want ErrInvalidCatalog", err)
	}
}

func TestQualifiedID(t *testing.T) {
	if got := (Component{ID: "rehlds"}).QualifiedID(); got != "rehlds" {
		t.Errorf("bare QualifiedID = %q, want rehlds", got)
	}
	if got := (Component{ID: "mod", CatalogID: "csdm"}).QualifiedID(); got != "csdm:mod" {
		t.Errorf("qualified QualifiedID = %q, want csdm:mod", got)
	}
}

func TestCatalogDescribe(t *testing.T) {
	if got := (Catalog{Source: "/tmp/x.yaml"}).Describe(); got != "/tmp/x.yaml" {
		t.Errorf("Describe = %q, want /tmp/x.yaml", got)
	}
	if got := (Catalog{Name: "CSDM"}).Describe(); got != "CSDM" {
		t.Errorf("Describe = %q, want CSDM", got)
	}
	if got := (Catalog{}).Describe(); got != "embedded catalog" {
		t.Errorf("Describe = %q, want embedded catalog", got)
	}
}
