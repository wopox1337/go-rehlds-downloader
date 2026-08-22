package entity

import "errors"

// Typed failure modes shared by the use cases and the public application
// service. Use cases wrap these sentinels so callers can classify failures
// with errors.Is without depending on human-readable messages.
var (
	// ErrNoComponents is returned when a run request carries no components.
	ErrNoComponents = errors.New("no components selected")
	// ErrNoActiveSources is returned when a component exposes no source for
	// the requested target OS.
	ErrNoActiveSources = errors.New("no active sources for component")
	// ErrNoBinaryAsset is returned when a release exposes no installable
	// binary archive (no .zip/.tar.gz asset matching the asset pattern).
	ErrNoBinaryAsset = errors.New("no binary archive asset found in release")
	// ErrIncompatibleTarget is returned when a component is requested for a
	// game/platform it does not support. Compatibility is evaluated before
	// resolution so incompatible components never reach the network.
	ErrIncompatibleTarget = errors.New("component is not compatible with the target game/platform")
	// ErrDependencyCycle is returned when a dependency graph contains a cycle
	// and therefore no deterministic dependency order can be produced.
	ErrDependencyCycle = errors.New("dependency cycle detected")

	// Resolution failures.
	//
	// ErrUnknownComponent is returned when a requirement or a dependency
	// references a component id that no catalog provides.
	ErrUnknownComponent = errors.New("unknown component")
	// ErrVersionNotFound is returned when a pinned version is not declared by
	// its component.
	ErrVersionNotFound = errors.New("version is not declared by its component")
	// ErrVersionYanked is returned when the selected or pinned version is
	// yanked and therefore must not be installed.
	ErrVersionYanked = errors.New("version is yanked")
	// ErrUnsatisfiable is returned when no version of a component satisfies
	// the merged version constraints (or a pinned version conflicts with them,
	// or the constraint system admits no consistent assignment).
	ErrUnsatisfiable = errors.New("no version satisfies the version constraints")
	// ErrUnknownProfile is returned when a manifest (or another selection)
	// references a profile id that the effective catalog does not define.
	ErrUnknownProfile = errors.New("unknown profile")
	// ErrUnknownGame is returned when a request carries a game id that is not
	// declared by the effective catalog's games registry.
	ErrUnknownGame = errors.New("unknown game")

	// Catalog loading and composition failures.
	//
	// ErrNoCatalogs is returned when catalog composition receives no catalog.
	ErrNoCatalogs = errors.New("no component catalogs")
	// ErrInvalidCatalog marks a catalog that failed schema/declarative
	// validation; it is deliberately distinct from network/IO failures so
	// callers can tell a bad remote catalog from a transient fetch problem.
	ErrInvalidCatalog = errors.New("invalid component catalog")
	// ErrMissingCatalogID is returned when a secondary catalog omits the
	// catalog: { id: ... } header needed to qualify its component IDs.
	ErrMissingCatalogID = errors.New("catalog has no id")
	// ErrDuplicateCatalogID is returned when two secondary catalogs declare
	// the same catalog id.
	ErrDuplicateCatalogID = errors.New("duplicate catalog id")
	// ErrDuplicateComponentID is returned when two components resolve to the
	// same effective (possibly qualified) component id.
	ErrDuplicateComponentID = errors.New("duplicate component id")
	// ErrDuplicateProfileID is returned when two catalogs declare profiles
	// that resolve to the same effective (possibly qualified) profile id.
	ErrDuplicateProfileID = errors.New("duplicate profile id")
	// ErrUnsupportedCatalogScheme is returned when a catalog source uses a
	// scheme other than HTTPS (or a local file path).
	ErrUnsupportedCatalogScheme = errors.New("unsupported catalog source scheme")
	// ErrRemoteCatalogFetch marks a failure to retrieve a remote catalog
	// (transport/HTTP errors), as opposed to an invalid catalog document.
	ErrRemoteCatalogFetch = errors.New("failed to fetch remote catalog")
	// ErrRemoteCatalogTooLarge is returned when a remote catalog exceeds the
	// configured size limit.
	ErrRemoteCatalogTooLarge = errors.New("remote catalog exceeds size limit")

	// Manifest failures.
	//
	// ErrInvalidManifest marks a manifest document that failed schema or
	// declarative validation; it is deliberately distinct from IO failures so
	// callers can tell a bad document from an unreadable file.
	ErrInvalidManifest = errors.New("invalid manifest")
)
