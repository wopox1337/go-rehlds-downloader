// Package version provides a small standalone semantic-version and constraint
// abstraction for the version resolver. It deliberately knows nothing about
// components, catalogs, downloads, installation or presentation — it only
// parses, compares and constrains semantic versions.
//
// Parsing and matching delegate to the established, well-tested
// github.com/Masterminds/semver/v3 implementation; this package fixes its
// surface, normalizes failures into typed sentinels and documents the exact
// accepted syntax so matching stays deterministic.
//
// # Version syntax
//
// A version is SemVer 2.0.0 (major.minor.patch with optional prerelease and
// build metadata) parsed with relaxed, coercing rules:
//
//	1.2.3                full version
//	1.2.3-beta.1+build.5 prerelease and build metadata
//	1.2                  coerced to 1.2.0
//	1                    coerced to 1.0.0
//	v1.2.3               lowercase v prefix accepted (normalized away)
//	01.2.03              leading zeros tolerated and normalized to 1.2.3
//
// Versions with more than three numeric segments ("1.2.3.4") and malformed
// prerelease or build identifiers are rejected with ErrInvalidVersion.
// Comparison follows SemVer precedence: build metadata is ignored,
// prereleases sort below their release ("1.0.0-beta < 1.0.0"), numeric
// prerelease identifiers sort below alphanumeric ones ("1.0.0-1 <
// 1.0.0-alpha") and a shorter identifier sorts below a longer one sharing the
// same prefix ("1.0.0-alpha < 1.0.0-alpha.1").
//
// # Constraint syntax
//
// A constraint combines conditions with AND (comma or whitespace) and OR
// ("||"); spaces around operators and versions are tolerated:
//
//	1.2.3                exact (= 1.2.3)
//	!=1.2.3              not equal
//	>1.2.3               greater than
//	>=1.2.3              greater than or equal
//	<1.2.3               less than
//	<=1.2.3              less than or equal
//	^1.2.3               compatible release (>=1.2.3, <2.0.0)
//	~1.2.3               patch-compatible (>=1.2.3, <1.3.0)
//	1.2.x, 1.*, *        wildcard ranges
//	1.2.3 - 2.0.0        inclusive hyphen range
//	>=1.2.0, <2.0.0      AND (comma or space)
//	^1.0.0 || ^2.0.0     OR
//	<empty>              matches every release version (same as *)
//
// Caret constraints follow SemVer 2.0.0 rules: ^1.2.3 matches >=1.2.3 and
// <2.0.0, ^0.2.3 matches >=0.2.3 and <0.3.0, ^0.0.3 matches >=0.0.3 and
// <0.0.4.
//
// Matching is deterministic. A constraint only matches prerelease versions
// when the constraint itself mentions a prerelease (e.g. ">=1.2.3-rc.1") or
// when prerelease matching is explicitly enabled with
// Constraint.AllowPrerelease; otherwise prerelease versions are excluded. An
// empty constraint therefore matches every release version but no prerelease
// version unless opted in.
//
// Invalid versions and constraints yield typed errors — ErrInvalidVersion and
// ErrInvalidConstraint — that wrap the offending input, so callers can
// classify failures with errors.Is while keeping actionable messages.
package version
