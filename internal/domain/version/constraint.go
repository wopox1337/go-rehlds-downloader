package version

import (
	"fmt"

	semver "github.com/Masterminds/semver/v3"
)

// Constraint is an immutable parsed version constraint that matches semantic
// versions. The zero value is invalid: obtain a Constraint with
// ParseConstraint or MustParseConstraint. Match panics on the zero value.
type Constraint struct {
	c *semver.Constraints
}

// ParseConstraint parses s as a version constraint using the syntax documented
// in the package doc. An empty string is a valid constraint equivalent to "*":
// it matches every release version. Any other invalid input returns an error
// satisfying ErrInvalidConstraint.
func ParseConstraint(s string) (Constraint, error) {
	if s == "" {
		s = "*"
	}
	c, err := semver.NewConstraint(s)
	if err != nil {
		return Constraint{}, fmt.Errorf("%w %q: %v", ErrInvalidConstraint, s, err)
	}
	return Constraint{c: c}, nil
}

// MustParseConstraint is ParseConstraint but panics when parsing fails. It is
// intended for tests and package-level constants.
func MustParseConstraint(s string) Constraint {
	c, err := ParseConstraint(s)
	if err != nil {
		panic(err)
	}
	return c
}

// IsZero reports whether c is the zero value. Only ParseConstraint and
// MustParseConstraint return non-zero constraints.
func (c Constraint) IsZero() bool { return c.c == nil }

// Match reports whether v satisfies c under the deterministic semantics
// documented in the package doc.
func (c Constraint) Match(v Version) bool {
	return c.valid().Check(v.valid())
}

// AllowPrerelease returns a copy of c that also matches prerelease versions,
// regardless of whether the constraint text mentions one. The receiver is
// unchanged.
func (c Constraint) AllowPrerelease() Constraint {
	cp := *c.valid()
	cp.IncludePrerelease = true
	return Constraint{c: &cp}
}

// String returns the canonical normalized form of the constraint (spaces for
// AND, " || " for OR); the zero value renders as "".
func (c Constraint) String() string {
	if c.IsZero() {
		return ""
	}
	return c.c.String()
}

func (c Constraint) valid() *semver.Constraints {
	if c.c == nil {
		panic("version: operation on the zero Constraint")
	}
	return c.c
}
