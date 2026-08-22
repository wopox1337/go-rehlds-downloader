package entity

import (
	"errors"
	"strings"
	"testing"
)

func TestProfileVersionRequirements(t *testing.T) {
	p := Profile{
		ID: "csdm",
		Requirements: []ComponentRequirement{
			{ID: "rehlds"},
			{ID: "regamedll", Version: "5.26.2.712"},
			{ID: "csdm_mod", Constraint: "^2.0.0"},
		},
	}
	got := p.VersionRequirements()
	if len(got) != 3 {
		t.Fatalf("requirements = %d, want 3", len(got))
	}
	for i, want := range []VersionRequirement{
		{ID: "rehlds", Source: "profile:csdm"},
		{ID: "regamedll", Version: "5.26.2.712", Source: "profile:csdm"},
		{ID: "csdm_mod", Constraint: "^2.0.0", Source: "profile:csdm"},
	} {
		if got[i] != want {
			t.Errorf("requirement #%d = %+v, want %+v", i, got[i], want)
		}
	}
}

func TestManifestExplicitRequirements(t *testing.T) {
	m := Manifest{
		SchemaVersion: ManifestSchemaVersion,
		Components: []ComponentRequirement{
			{ID: "rehlds"},
			{ID: "regamedll", Version: "5.26.2.712"},
		},
	}
	got := m.ExplicitRequirements()
	if len(got) != 2 || got[0].Source != "manifest" || got[1].ID != "regamedll" || got[1].Version != "5.26.2.712" {
		t.Errorf("explicit requirements = %+v, want manifest-sourced entries", got)
	}
}

func TestMergeVersionRequirements(t *testing.T) {
	profile := []VersionRequirement{
		{ID: "rehlds", Constraint: "^1.0", Source: "profile:minimal"},
		{ID: "reapi", Source: "profile:minimal"},
		{ID: "metamod_r", Source: "profile:minimal"},
	}
	explicit := []VersionRequirement{
		{ID: "reapi", Version: "1.2.133", Source: "manifest"},
		{ID: "amxmodx", Source: "manifest"},
	}

	got := MergeVersionRequirements(profile, explicit)

	want := []VersionRequirement{
		// Profile order is preserved; the overridden entry keeps its position
		// and takes the explicit definition.
		{ID: "rehlds", Constraint: "^1.0", Source: "profile:minimal"},
		{ID: "reapi", Version: "1.2.133", Source: "manifest"},
		{ID: "metamod_r", Source: "profile:minimal"},
		// Explicit-only entries are appended in their own order.
		{ID: "amxmodx", Source: "manifest"},
	}
	if len(got) != len(want) {
		t.Fatalf("merged = %d entries, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("merged[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}

	// Degenerate cases keep determinism.
	if got := MergeVersionRequirements(nil, explicit); len(got) != 2 || got[0].ID != "reapi" {
		t.Errorf("empty primary merge = %+v", got)
	}
	if got := MergeVersionRequirements(profile, nil); len(got) != 3 || got[0].ID != "rehlds" {
		t.Errorf("empty override merge = %+v", got)
	}
	if got := MergeVersionRequirements(nil, nil); len(got) != 0 {
		t.Errorf("empty merge = %+v", got)
	}
}

// TestMergePrecedenceContract pins the explicit-over-profile contract for
// every version/constraint combination (#43 builds on top of this): the
// explicit entry REPLACES the profile entry wholesale — it never merges with,
// narrows or inherits the profile's contribution.
func TestMergePrecedenceContract(t *testing.T) {
	tests := []struct {
		name     string
		profile  ComponentRequirement
		explicit ComponentRequirement
		want     VersionRequirement
	}{
		{
			name:     "profile pin + explicit constraint",
			profile:  ComponentRequirement{ID: "mod", Version: "1.0.0"},
			explicit: ComponentRequirement{ID: "mod", Constraint: "^2.0.0"},
			want:     VersionRequirement{ID: "mod", Constraint: "^2.0.0"},
		},
		{
			name:     "profile constraint + explicit pin",
			profile:  ComponentRequirement{ID: "mod", Constraint: "^1.0.0"},
			explicit: ComponentRequirement{ID: "mod", Version: "2.5.0"},
			want:     VersionRequirement{ID: "mod", Version: "2.5.0"},
		},
		{
			name:     "constraint + constraint",
			profile:  ComponentRequirement{ID: "mod", Constraint: "^1.0.0"},
			explicit: ComponentRequirement{ID: "mod", Constraint: "<3.0.0"},
			want:     VersionRequirement{ID: "mod", Constraint: "<3.0.0"},
		},
		{
			name:     "pin + pin",
			profile:  ComponentRequirement{ID: "mod", Version: "1.0.0"},
			explicit: ComponentRequirement{ID: "mod", Version: "2.5.0"},
			want:     VersionRequirement{ID: "mod", Version: "2.5.0"},
		},
		{
			name:     "bare explicit drops profile constraint",
			profile:  ComponentRequirement{ID: "mod", Constraint: "^1.0.0"},
			explicit: ComponentRequirement{ID: "mod"},
			want:     VersionRequirement{ID: "mod"},
		},
	}
	for _, tc := range tests {
		p := Profile{ID: "p", Requirements: []ComponentRequirement{tc.profile}}
		m := Manifest{SchemaVersion: ManifestSchemaVersion, Components: []ComponentRequirement{tc.explicit}}
		got, err := m.EffectiveRequirements(func(string) (Profile, bool) { return p, true })
		if err != nil {
			t.Errorf("%s: EffectiveRequirements: %v", tc.name, err)
			continue
		}
		if len(got) != 1 || got[0].ID != tc.want.ID || got[0].Version != tc.want.Version || got[0].Constraint != tc.want.Constraint {
			t.Errorf("%s: merged = %+v, want %+v", tc.name, got[0], tc.want)
		}
	}
}

func TestManifestEffectiveRequirements(t *testing.T) {
	catalog := map[string]Profile{
		"minimal": {ID: "minimal", Requirements: []ComponentRequirement{{ID: "rehlds"}, {ID: "reapi"}}},
		"full": {ID: "full", Requirements: []ComponentRequirement{
			{ID: "rehlds"},
			{ID: "reapi"},
			{ID: "metamod_r"},
			{ID: "amxmodx", Constraint: "^1.10"},
		}},
	}
	lookup := func(id string) (Profile, bool) {
		p, ok := catalog[id]
		return p, ok
	}

	// Minimal-style profile alone.
	m := Manifest{SchemaVersion: ManifestSchemaVersion, Profile: "minimal"}
	reqs, err := m.EffectiveRequirements(lookup)
	if err != nil {
		t.Fatalf("minimal profile: %v", err)
	}
	if len(reqs) != 2 || reqs[0].ID != "rehlds" || reqs[1].ID != "reapi" {
		t.Errorf("minimal requirements = %+v", reqs)
	}

	// Full-style profile with an explicit pin overriding one member.
	m = Manifest{
		SchemaVersion: ManifestSchemaVersion,
		Profile:       "full",
		Components:    []ComponentRequirement{{ID: "amxmodx", Version: "1.8.2"}},
	}
	reqs, err = m.EffectiveRequirements(lookup)
	if err != nil {
		t.Fatalf("full profile: %v", err)
	}
	if len(reqs) != 4 {
		t.Fatalf("full requirements = %d entries, want 4: %+v", len(reqs), reqs)
	}
	last := reqs[len(reqs)-1]
	if last.ID != "amxmodx" || last.Version != "1.8.2" || last.Constraint != "" || last.Source != "manifest" {
		t.Errorf("overridden amxmodx = %+v, want the explicit pin to win wholesale", last)
	}

	// Explicit components only.
	m = Manifest{SchemaVersion: ManifestSchemaVersion, Components: []ComponentRequirement{{ID: "rehlds"}}}
	reqs, err = m.EffectiveRequirements(lookup)
	if err != nil {
		t.Fatalf("explicit only: %v", err)
	}
	if len(reqs) != 1 || reqs[0].Source != "manifest" {
		t.Errorf("explicit-only requirements = %+v", reqs)
	}

	// Unknown profile reference fails with the typed sentinel.
	m = Manifest{SchemaVersion: ManifestSchemaVersion, Profile: "nope"}
	_, err = m.EffectiveRequirements(lookup)
	if !errors.Is(err, ErrUnknownProfile) || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("unknown profile error = %v, want ErrUnknownProfile naming the id", err)
	}

	// Whitespace around a known id still resolves.
	m = Manifest{SchemaVersion: ManifestSchemaVersion, Profile: " minimal "}
	if _, err = m.EffectiveRequirements(lookup); err != nil {
		t.Errorf("whitespace-padded profile id: %v", err)
	}
}

func TestResolveDirectRequirementConstraint(t *testing.T) {
	components := []Component{
		{
			ID: "app",
			Versions: []ComponentVersion{
				{Version: "1.0.0"},
				{Version: "1.4.0"},
				{Version: "2.0.0"},
				{Version: "2.1.0"},
			},
		},
	}
	r, err := NewResolver(components)
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}

	// The constraint filters candidates: highest version within ^1.0 wins.
	resolution, err := r.Resolve(ResolutionRequest{
		Requirements: []VersionRequirement{{ID: "app", Constraint: "^1.0"}},
	})
	if err != nil {
		t.Fatalf("resolve ^1.0: %v", err)
	}
	if resolution.Components["app"].Version != "1.4.0" {
		t.Errorf("version = %q, want 1.4.0", resolution.Components["app"].Version)
	}

	// Without a constraint the latest wins.
	resolution, err = r.Resolve(ResolutionRequest{
		Requirements: []VersionRequirement{{ID: "app"}},
	})
	if err != nil {
		t.Fatalf("resolve latest: %v", err)
	}
	if resolution.Components["app"].Version != "2.1.0" {
		t.Errorf("version = %q, want 2.1.0", resolution.Components["app"].Version)
	}

	// A pin conflicting with the requirement constraint is unsatisfiable,
	// not silently overridden.
	_, err = r.Resolve(ResolutionRequest{
		Requirements: []VersionRequirement{{ID: "app", Version: "2.1.0", Constraint: "^1.0"}},
	})
	if !errors.Is(err, ErrUnsatisfiable) {
		t.Errorf("conflicting pin/constraint error = %v, want ErrUnsatisfiable", err)
	}
}

func TestResolveMergesProfileAndExplicitConstraints(t *testing.T) {
	components := []Component{
		{
			ID: "mod",
			Versions: []ComponentVersion{
				{Version: "1.0.0"},
				{Version: "1.5.0"},
				{Version: "1.9.0"},
				{Version: "2.0.0"},
			},
		},
	}
	r, err := NewResolver(components)
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}

	resolution, err := r.Resolve(ResolutionRequest{
		Requirements: []VersionRequirement{
			{ID: "mod", Constraint: ">=1.5.0", Source: "profile:full"},
			{ID: "mod", Constraint: "<2.0.0", Source: "manifest"},
		},
	})
	if err == nil {
		t.Fatalf("duplicate component ids must be rejected, got %+v", resolution)
	}
	if !strings.Contains(err.Error(), "more than once") {
		t.Errorf("error = %v, want duplicate-id rejection", err)
	}

	// The same constraints merged into ONE requirement select the highest
	// matching version — this is how EffectiveRequirements feeds the resolver
	// after merging profile + manifest contributions for the same id.
	resolution, err = r.Resolve(ResolutionRequest{
		Requirements: []VersionRequirement{{ID: "mod", Constraint: ">=1.5.0 <2.0.0"}},
	})
	if err != nil {
		t.Fatalf("merged constraint resolve: %v", err)
	}
	if resolution.Components["mod"].Version != "1.9.0" {
		t.Errorf("version = %q, want 1.9.0", resolution.Components["mod"].Version)
	}
}

func TestResolveSurfacesProvenanceInDiagnostics(t *testing.T) {
	components := []Component{
		{
			ID:       "mod",
			Versions: []ComponentVersion{{Version: "1.0.0"}, {Version: "2.0.0"}},
		},
	}
	r, err := NewResolver(components)
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}

	resolution, err := r.Resolve(ResolutionRequest{
		Requirements: []VersionRequirement{{ID: "mod", Constraint: "^1.0", Source: "profile:minimal"}},
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	expl, ok := resolution.Explanations["mod"]
	if !ok {
		t.Fatalf("no explanation for mod: %+v", resolution)
	}
	found := false
	for _, src := range expl.ConstraintSources {
		if src.From == "profile:minimal" && src.Constraint == "^1.0" {
			found = true
		}
	}
	if !found {
		t.Errorf("constraint sources = %+v, want the profile provenance", expl.ConstraintSources)
	}
}
