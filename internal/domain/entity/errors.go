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
)
