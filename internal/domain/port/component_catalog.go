package port

import "github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"

// ComponentCatalog provides the list of known downloadable components,
// composed from one or more source catalogs.
type ComponentCatalog interface {
	List() []entity.Component
	// Games returns the effective target games of the composed catalog, in
	// declaration order (declared games first, derived games after).
	Games() []entity.Game
	FindByID(id string) (entity.Component, bool)
	// Catalogs returns the source catalogs that were composed into this
	// effective catalog, in composition order (provenance/metadata).
	Catalogs() []entity.Catalog
	// Profiles returns the effective reusable stacks of the composed catalog,
	// in composition order (primary catalog profiles first, bare ids;
	// secondary catalog profiles carry qualified ids).
	Profiles() []entity.Profile
	// FindProfile returns the composed profile registered under the effective
	// (possibly catalog-qualified) id, reporting whether it exists.
	FindProfile(id string) (entity.Profile, bool)
}
