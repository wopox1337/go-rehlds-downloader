package config

import "testing"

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
