package version

import (
	"errors"
	"testing"
)

func TestParseConstraintAcceptsValid(t *testing.T) {
	for _, s := range []string{
		"",
		"*",
		"1.2.3",
		"=1.2.3",
		"!=1.2.3",
		">1.2.3",
		">=1.2.3",
		"<1.2.3",
		"<=1.2.3",
		"^1.2.3",
		"~1.2.3",
		"1.2.x",
		"1.*",
		"1.2.3 - 2.0.0",
		">=1.2.0, <2.0.0",
		">=1.2.0 <2.0.0",
		">= 1.2.3",
		"^1.0.0 || ^2.0.0",
		">=1.0.0-rc.1",
	} {
		c, err := ParseConstraint(s)
		if err != nil {
			t.Errorf("ParseConstraint(%q) = %v, want nil", s, err)
			continue
		}
		if c.IsZero() {
			t.Errorf("ParseConstraint(%q) returned the zero Constraint", s)
		}
	}
}

func TestParseConstraintRejectsInvalid(t *testing.T) {
	for _, s := range []string{
		"foo",
		">=foo",
		">",
		"<",
		"^",
		"~",
		"1.2.3 -",
		"1.2.3 && 2.0.0",
		"1.2.3 garbage",
	} {
		c, err := ParseConstraint(s)
		if err == nil {
			t.Errorf("ParseConstraint(%q) succeeded with %q, want an error", s, c)
			continue
		}
		if !errors.Is(err, ErrInvalidConstraint) {
			t.Errorf("ParseConstraint(%q) err = %v, want errors.Is(err, ErrInvalidConstraint)", s, err)
		}
	}
}

func TestConstraintMatching(t *testing.T) {
	cases := []struct {
		constraint string
		version    string
		want       bool
	}{
		// exact
		{"1.2.3", "1.2.3", true},
		{"1.2.3", "1.2.4", false},
		{"1.2.3", "1.2.3-beta", false},
		{"=1.2.3", "1.2.3", true},
		{"1.2", "1.2.0", true},
		{"1.2", "1.2.9", true},
		// comparison operators
		{">1.0.0", "1.0.0", false},
		{">1.0.0", "1.0.1", true},
		{">=1.0.0", "1.0.0", true},
		{"<2.0.0", "2.0.0", false},
		{"<2.0.0", "1.9.9", true},
		{"<=1.2.3", "1.2.3", true},
		{"!=1.2.3", "1.2.3", false},
		{"!=1.2.3", "1.2.4", true},
		// caret (compatible release)
		{"^1.2.3", "1.2.3", true},
		{"^1.2.3", "1.9.9", true},
		{"^1.2.3", "2.0.0", false},
		{"^1.2.3", "1.2.2", false},
		{"^0.2.3", "0.2.9", true},
		{"^0.2.3", "0.3.0", false},
		{"^0.0.3", "0.0.3", true},
		{"^0.0.3", "0.0.4", false},
		// tilde (patch compatible)
		{"~1.2.3", "1.2.9", true},
		{"~1.2.3", "1.3.0", false},
		{"~1.2", "1.2.9", true},
		{"~1.2", "1.3.0", false},
		// wildcards
		{"1.2.x", "1.2.9", true},
		{"1.2.x", "1.3.0", false},
		{"1.*", "1.9.9", true},
		{"1.*", "2.0.0", false},
		{"*", "0.0.1", true},
		{"*", "99.99.99", true},
		// hyphen range
		{"1.2.3 - 2.0.0", "1.2.3", true},
		{"1.2.3 - 2.0.0", "2.0.0", true},
		{"1.2.3 - 2.0.0", "2.0.1", false},
		{"1.2.3 - 2.0.0", "1.2.2", false},
		// AND
		{">=1.2.0, <2.0.0", "1.5.0", true},
		{">=1.2.0, <2.0.0", "2.0.0", false},
		{">=1.2.0, <2.0.0", "1.1.0", false},
		{">=1.2.0 <2.0.0", "1.5.0", true},
		{">=1.2.0 <2.0.0", "2.0.0", false},
		// OR
		{"^1.0.0 || ^2.0.0", "1.5.0", true},
		{"^1.0.0 || ^2.0.0", "2.5.0", true},
		{"^1.0.0 || ^2.0.0", "3.0.0", false},
		// empty matches every release version
		{"", "0.0.1", true},
		{"", "99.99.99", true},
	}
	for _, tc := range cases {
		c := MustParseConstraint(tc.constraint)
		v := MustParse(tc.version)
		if got := c.Match(v); got != tc.want {
			t.Errorf("(%q).Match(%q) = %v, want %v", tc.constraint, tc.version, got, tc.want)
		}
	}
}

func TestConstraintPrereleaseMatching(t *testing.T) {
	release := MustParseConstraint(">=1.0.0")
	if release.Match(MustParse("1.1.0-beta.1")) {
		t.Error("(>=1.0.0).Match(1.1.0-beta.1) = true, want false: prereleases must be excluded by default")
	}

	pre := MustParseConstraint(">=1.0.0-rc.1")
	if !pre.Match(MustParse("1.1.0-beta.1")) {
		t.Error("(>=1.0.0-rc.1).Match(1.1.0-beta.1) = false, want true")
	}
	if pre.Match(MustParse("1.0.0-alpha.1")) {
		t.Error("(>=1.0.0-rc.1).Match(1.0.0-alpha.1) = true, want false: alpha.1 < rc.1")
	}

	incl := release.AllowPrerelease()
	if !incl.Match(MustParse("1.1.0-beta.1")) {
		t.Error("(>=1.0.0).AllowPrerelease().Match(1.1.0-beta.1) = false, want true")
	}
	if release.Match(MustParse("1.1.0-beta.1")) {
		t.Error("AllowPrerelease mutated its receiver")
	}
}

func TestConstraintConflictingNeverMatches(t *testing.T) {
	c := MustParseConstraint(">=2.0.0, <1.0.0")
	for _, v := range []string{"0.0.1", "1.5.0", "2.5.0", "99.0.0"} {
		if c.Match(MustParse(v)) {
			t.Errorf("(>=2.0.0, <1.0.0).Match(%q) = true, want false", v)
		}
	}
}

func TestConstraintString(t *testing.T) {
	cases := map[string]string{
		"1.2.3":            "1.2.3",
		"":                 "*",
		">=1.2.0, <2.0.0":  ">=1.2.0 <2.0.0",
		"1.2.3 - 2.0.0":    ">=1.2.3 <=2.0.0",
		"^1.0.0 || ^2.0.0": "^1.0.0 || ^2.0.0",
	}
	for in, want := range cases {
		c := MustParseConstraint(in)
		if got := c.String(); got != want {
			t.Errorf("ParseConstraint(%q).String() = %q, want %q", in, got, want)
		}
	}
}

func TestConstraintIsZero(t *testing.T) {
	var z Constraint
	if !z.IsZero() {
		t.Error("zero Constraint must report IsZero")
	}
	if z.String() != "" {
		t.Errorf("zero Constraint String() = %q, want \"\"", z.String())
	}
}
