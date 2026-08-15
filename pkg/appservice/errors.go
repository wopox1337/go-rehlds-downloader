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
)

// Facade-level sentinels produced by service request validation.
var (
	// ErrComponentNotFound is returned when a requested component ID is not
	// present in the catalog.
	ErrComponentNotFound = errors.New("component not found")
	// ErrInvalidTargetOS is returned when a request carries an unknown target
	// OS. Valid values are "linux", "win32" (or its alias "windows") and "".
	ErrInvalidTargetOS = errors.New("invalid target OS")
)
