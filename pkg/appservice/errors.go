package appservice

import (
	"errors"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// Domain sentinels are re-exported so embedded callers can classify failures
// with errors.Is without importing internal packages. They are produced by the
// use cases and wrapped with context by the service methods.
var (
	// ErrNoComponents is returned when a request carries no component IDs.
	ErrNoComponents = entity.ErrNoComponents
	// ErrNoActiveSources is returned when a component exposes no source for
	// the requested target OS.
	ErrNoActiveSources = entity.ErrNoActiveSources
	// ErrNoBinaryAsset is returned when a release exposes no installable
	// binary archive.
	ErrNoBinaryAsset = entity.ErrNoBinaryAsset
	// ErrIncompatibleTarget is returned when a requested component is not
	// compatible with the target game/platform of a plan or install request.
	ErrIncompatibleTarget = entity.ErrIncompatibleTarget
	// Resolution sentinels: ErrUnknownComponent marks a requirement or
	// dependency referencing a component no catalog provides;
	// ErrVersionNotFound / ErrVersionYanked mark a missing or yanked pinned
	// version; ErrUnsatisfiable marks a component with no version satisfying
	// the merged constraints; ErrDependencyCycle marks a resolved graph with
	// no install order.
	ErrUnknownComponent = entity.ErrUnknownComponent
	ErrVersionNotFound  = entity.ErrVersionNotFound
	ErrVersionYanked    = entity.ErrVersionYanked
	ErrUnsatisfiable    = entity.ErrUnsatisfiable
	ErrDependencyCycle  = entity.ErrDependencyCycle
	// Catalog loading sentinels: ErrInvalidCatalog marks a catalog that failed
	// schema validation; ErrRemoteCatalogFetch marks a network failure (the two
	// are deliberately distinguishable); ErrUnsupportedCatalogScheme is raised
	// for non-https remote sources; ErrMissingCatalogID / ErrDuplicateCatalogID
	// / ErrDuplicateComponentID / ErrNoCatalogs describe composition problems.
	ErrInvalidCatalog           = entity.ErrInvalidCatalog
	ErrRemoteCatalogFetch       = entity.ErrRemoteCatalogFetch
	ErrUnsupportedCatalogScheme = entity.ErrUnsupportedCatalogScheme
	ErrMissingCatalogID         = entity.ErrMissingCatalogID
	ErrDuplicateCatalogID       = entity.ErrDuplicateCatalogID
	ErrDuplicateComponentID     = entity.ErrDuplicateComponentID
	ErrDuplicateProfileID       = entity.ErrDuplicateProfileID
	ErrNoCatalogs               = entity.ErrNoCatalogs
	ErrRemoteCatalogTooLarge    = entity.ErrRemoteCatalogTooLarge
)

// Manifest and profile sentinels produced by manifest-derived requests.
var (
	// ErrInvalidManifest marks a manifest document that failed schema or
	// declarative validation (as opposed to an unreadable file).
	ErrInvalidManifest = entity.ErrInvalidManifest
	// ErrUnknownProfile is returned when a request references a profile id
	// the effective catalog does not define.
	ErrUnknownProfile = entity.ErrUnknownProfile
)

// Facade-level sentinels produced by service request validation.
var (
	// ErrComponentNotFound is returned when a requested component ID is not
	// present in the catalog.
	ErrComponentNotFound = errors.New("component not found")
	// ErrInvalidTargetOS is returned when a request carries an unknown target
	// OS. Valid values are "linux", "win32" (or its alias "windows") and "".
	ErrInvalidTargetOS = errors.New("invalid target OS")
	// ErrUnknownGame is returned when a request carries a game id that is not
	// present in the catalog's games registry. Use ListGames to discover the
	// known ids. It aliases the domain sentinel so classification works
	// across layers.
	ErrUnknownGame = entity.ErrUnknownGame
)
