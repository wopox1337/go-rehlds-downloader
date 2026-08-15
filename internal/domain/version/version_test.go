package version

import (
	"errors"
	"testing"
)

func TestParseAcceptsFullSemVer(t *testing.T) {
	for _, s := range []string{
		"1.2.3",
		"1.2.3-beta.1+build.5",
		"v1.2.3",
		"0.0.0",
		"10.20.30",
	} {
		v, err := Parse(s)
		if err != nil {
			t.Fatalf("Parse(%q) = %v, want nil", s, err)
		}
		if v.IsZero() {
			t.Errorf("Parse(%q) returned the zero Version", s)
		}
	}
}

func TestParseCoercesPartialVersions(t *testing.T) {
	cases := map[string]string{
		"1":     "1.0.0",
		"1.2":   "1.2.0",
		"v1":    "1.0.0",
		"v1.2":  "1.2.0",
		"01.02": "1.2.0",
	}
	for in, want := range cases {
		v, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q) = %v, want nil", in, err)
		}
		if got := v.String(); got != want {
			t.Errorf("Parse(%q).String() = %q, want %q", in, got, want)
		}
	}
}

func TestParseNormalizesString(t *testing.T) {
	cases := map[string]string{
		"v1.2.3":               "1.2.3",
		"1.2.3-beta.1+build.5": "1.2.3-beta.1+build.5",
		"01.2.03":              "1.2.3",
	}
	for in, want := range cases {
		v, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q) = %v, want nil", in, err)
		}
		if got := v.String(); got != want {
			t.Errorf("Parse(%q).String() = %q, want %q", in, got, want)
		}
	}
}

func TestParseRejectsInvalid(t *testing.T) {
	for _, s := range []string{
		"",
		"   ",
		"1.2.3.4",
		"1.2.3.4-beta",
		"not-a-version",
		"foo",
		"1..2",
		"1.2.3-",
		"1.2.3+",
		"-1.2.3",
		" 1.2.3",
		"1.2.3 ",
	} {
		v, err := Parse(s)
		if err == nil {
			t.Errorf("Parse(%q) succeeded with %q, want an error", s, v)
			continue
		}
		if !errors.Is(err, ErrInvalidVersion) {
			t.Errorf("Parse(%q) err = %v, want errors.Is(err, ErrInvalidVersion)", s, err)
		}
	}
}

func TestVersionIsZero(t *testing.T) {
	var z Version
	if !z.IsZero() {
		t.Error("zero Version must report IsZero")
	}
	if z.String() != "" {
		t.Errorf("zero Version String() = %q, want \"\"", z.String())
	}
}

func TestVersionCompareOrdering(t *testing.T) {
	// Ascending SemVer precedence; build metadata is excluded on purpose.
	seq := []string{
		"1.0.0-alpha",
		"1.0.0-alpha.1",
		"1.0.0-alpha.beta",
		"1.0.0-beta",
		"1.0.0-beta.2",
		"1.0.0-beta.11",
		"1.0.0-rc.1",
		"1.0.0",
		"1.0.1",
		"1.1.0",
		"2.0.0",
	}
	for i := range seq {
		vi := MustParse(seq[i])
		for j := range seq {
			vj := MustParse(seq[j])
			switch {
			case i == j:
				if !vi.Equal(vj) || vi.Compare(vj) != 0 {
					t.Errorf("Compare(%q, %q) = %d, want equal", seq[i], seq[j], vi.Compare(vj))
				}
			case i < j:
				if !vi.Less(vj) || vi.Greater(vj) {
					t.Errorf("want %q < %q", seq[i], seq[j])
				}
			default:
				if !vj.Less(vi) {
					t.Errorf("want %q < %q", seq[j], seq[i])
				}
			}
		}
	}
}

func TestVersionBuildMetadataIgnoredInComparison(t *testing.T) {
	a := MustParse("1.0.0+build.1")
	b := MustParse("1.0.0+build.2")
	if !a.Equal(b) {
		t.Error("1.0.0+build.1 and 1.0.0+build.2 must compare equal")
	}
	if a.String() == b.String() {
		t.Errorf("build metadata must be preserved in String(): %q vs %q", a, b)
	}
}

func TestVersionSegments(t *testing.T) {
	v := MustParse("1.2.3-beta.4+meta.5")
	if v.Major() != 1 || v.Minor() != 2 || v.Patch() != 3 {
		t.Errorf("segments = %d.%d.%d, want 1.2.3", v.Major(), v.Minor(), v.Patch())
	}
	if v.Prerelease() != "beta.4" {
		t.Errorf("Prerelease() = %q, want %q", v.Prerelease(), "beta.4")
	}
	if v.Metadata() != "meta.5" {
		t.Errorf("Metadata() = %q, want %q", v.Metadata(), "meta.5")
	}
}
