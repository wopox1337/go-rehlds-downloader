package version

import (
	"fmt"

	semver "github.com/Masterminds/semver/v3"
)

// Version is an immutable parsed semantic version. The zero value is invalid:
// obtain a Version with Parse or MustParse. Methods other than IsZero and
// String panic on the zero value.
type Version struct {
	v *semver.Version
}

// Parse parses s as a semantic version using the coercing rules documented in
// the package doc. It returns an error satisfying ErrInvalidVersion when s is
// not a valid semantic version.
func Parse(s string) (Version, error) {
	v, err := semver.NewVersion(s)
	if err != nil {
		return Version{}, fmt.Errorf("%w %q: %v", ErrInvalidVersion, s, err)
	}
	return Version{v: v}, nil
}

// MustParse is Parse but panics when parsing fails. It is intended for tests
// and package-level constants.
func MustParse(s string) Version {
	v, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

// IsZero reports whether v is the zero value. Only Parse and MustParse return
// non-zero versions.
func (v Version) IsZero() bool { return v.v == nil }

// String returns the canonical "major.minor.patch[-prerelease][+metadata]"
// form; the zero value renders as "".
func (v Version) String() string {
	if v.IsZero() {
		return ""
	}
	return v.v.String()
}

// Compare returns -1, 0 or 1 when v is less than, equal to or greater than o
// under SemVer precedence (build metadata ignored).
func (v Version) Compare(o Version) int {
	return v.valid().Compare(o.valid())
}

// Less reports whether v sorts strictly before o.
func (v Version) Less(o Version) bool { return v.Compare(o) < 0 }

// Greater reports whether v sorts strictly after o.
func (v Version) Greater(o Version) bool { return v.Compare(o) > 0 }

// Equal reports whether v and o are the same version. Build metadata is
// ignored, so "1.0.0+build.1" equals "1.0.0+build.2".
func (v Version) Equal(o Version) bool { return v.Compare(o) == 0 }

// Major returns the major segment.
func (v Version) Major() uint64 { return v.valid().Major() }

// Minor returns the minor segment.
func (v Version) Minor() uint64 { return v.valid().Minor() }

// Patch returns the patch segment.
func (v Version) Patch() uint64 { return v.valid().Patch() }

// Prerelease returns the prerelease identifier ("" when absent), without the
// leading hyphen.
func (v Version) Prerelease() string { return v.valid().Prerelease() }

// Metadata returns the build metadata ("" when absent), without the leading
// plus sign.
func (v Version) Metadata() string { return v.valid().Metadata() }

func (v Version) valid() *semver.Version {
	if v.v == nil {
		panic("version: operation on the zero Version")
	}
	return v.v
}
