package version

import "errors"

// Typed failures of the semantic version layer. Parse and ParseConstraint wrap
// these sentinels around the offending input so callers can classify errors
// with errors.Is without depending on human-readable messages.
var (
	// ErrInvalidVersion is returned when a string cannot be parsed as a
	// semantic version.
	ErrInvalidVersion = errors.New("invalid semantic version")
	// ErrInvalidConstraint is returned when a string cannot be parsed as a
	// version constraint.
	ErrInvalidConstraint = errors.New("invalid version constraint")
)
