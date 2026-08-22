package entity

import (
	"errors"
	"strings"
	"testing"
)

func TestComposeProfilesEmpty(t *testing.T) {
	out, err := ComposeProfiles(nil)
	if err != nil {
		t.Fatalf("ComposeProfiles(nil): %v", err)
	}
	if len(out) != 0 {
		t.Errorf("expected no profiles, got %d", len(out))
	}
}

func TestComposeProfilesPrimaryStaysBare(t *testing.T) {
	catalogs := []Catalog{
		{
			Components: []Component{{ID: "rehlds"}},
			Profiles: []Profile{{
				ID:           "minimal",
				Requirements: []ComponentRequirement{{ID: "rehlds"}},
			}},
		},
	}
	out, err := ComposeProfiles(catalogs)
	if err != nil {
		t.Fatalf("ComposeProfiles: %v", err)
	}
	if len(out) != 1 || out[0].ID != "minimal" || out[0].Requirements[0].ID != "rehlds" {
		t.Fatalf("profiles = %+v, want bare minimal -> rehlds", out)
	}
}

func TestComposeProfilesSecondaryQualification(t *testing.T) {
	catalogs := []Catalog{
		{
			Components: []Component{{ID: "rehlds"}},
		},
		{
			ID:         "csdm",
			Components: []Component{{ID: "csdm_mod"}, {ID: "csdm_ui"}},
			Profiles: []Profile{
				{
					ID:   "csdm",
					Name: "Deathmatch stack",
					Requirements: []ComponentRequirement{
						{ID: "csdm_mod"},
						{ID: "rehlds"}, // primary catalog component: stays verbatim
					},
				},
				{
					ID:           "csdm_full",
					Requirements: []ComponentRequirement{{ID: "csdm_mod"}, {ID: "csdm_ui"}},
				},
			},
		},
	}

	out, err := ComposeProfiles(catalogs)
	if err != nil {
		t.Fatalf("ComposeProfiles: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("profiles = %d, want 2", len(out))
	}

	p := out[0]
	if p.ID != "csdm:csdm" {
		t.Errorf("profile id = %q, want csdm:csdm", p.ID)
	}
	reqs := p.Requirements
	if len(reqs) != 2 {
		t.Fatalf("requirements = %+v, want 2", reqs)
	}
	if reqs[0].ID != "csdm:csdm_mod" {
		t.Errorf("local requirement = %q, want qualified csdm:csdm_mod", reqs[0].ID)
	}
	if reqs[1].ID != "rehlds" {
		t.Errorf("foreign requirement = %q, want verbatim rehlds", reqs[1].ID)
	}

	if out[1].ID != "csdm:csdm_full" {
		t.Errorf("profile id = %q, want csdm:csdm_full", out[1].ID)
	}
	for i, want := range []string{"csdm:csdm_mod", "csdm:csdm_ui"} {
		if got := out[1].Requirements[i].ID; got != want {
			t.Errorf("requirements[%d] = %q, want %q", i, got, want)
		}
	}
}

func TestComposeProfilesDuplicateIDs(t *testing.T) {
	// A primary catalog keeps its profile ids verbatim, so a primary profile
	// named "ext:full" collides with a secondary catalog "ext" declaring the
	// local id "full" (composed to "ext:full").
	catalogs := []Catalog{
		{Profiles: []Profile{{ID: "ext:full", Requirements: []ComponentRequirement{{ID: "a"}}}}},
		{
			ID:       "ext",
			Profiles: []Profile{{ID: "full", Requirements: []ComponentRequirement{{ID: "b"}}}},
		},
	}
	_, err := ComposeProfiles(catalogs)
	if !errors.Is(err, ErrDuplicateProfileID) {
		t.Fatalf("expected ErrDuplicateProfileID, got %v", err)
	}
	if !strings.Contains(err.Error(), `"ext:full"`) {
		t.Errorf("error must name the effective duplicate id, got %q", err)
	}
}

// TestComposeProfilesNamespaceCoexistence pins the namespace contract for the
// review scenario: the same LOCAL profile id may exist in the primary catalog
// (bare) and in a secondary catalog (qualified) without colliding, and local
// references inside the secondary profile resolve against ITS OWN namespace.
// Pins and constraints survive qualification unchanged.
func TestComposeProfilesNamespaceCoexistence(t *testing.T) {
	catalogs := []Catalog{
		{
			Components: []Component{{ID: "rehlds"}, {ID: "reapi"}},
			Profiles: []Profile{{
				ID:           "csdm",
				Requirements: []ComponentRequirement{{ID: "rehlds"}, {ID: "reapi"}},
			}},
		},
		{
			ID:         "mods",
			Components: []Component{{ID: "csdm"}, {ID: "csdm_epilepsy"}},
			Profiles: []Profile{{
				ID:   "csdm",
				Name: "Deathmatch stack",
				Requirements: []ComponentRequirement{
					{ID: "csdm"},
					{ID: "csdm_epilepsy@2.1.0"},
					{ID: "rehlds"}, // primary component: foreign ref stays verbatim
				},
			}},
		},
	}

	out, err := ComposeProfiles(catalogs)
	if err != nil {
		t.Fatalf("ComposeProfiles: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("profiles = %d entries, want 2 (no collision): %+v", len(out), out)
	}

	byID := make(map[string]Profile, len(out))
	for _, p := range out {
		byID[p.ID] = p
	}
	primary, ok := byID["csdm"]
	if !ok {
		t.Fatalf("bare primary profile missing: %+v", byID)
	}
	for i, want := range []string{"rehlds", "reapi"} {
		if got := primary.Requirements[i].ID; got != want {
			t.Errorf("primary requirement #%d = %q, want bare %q", i, got, want)
		}
	}

	secondary, ok := byID["mods:csdm"]
	if !ok {
		t.Fatalf("qualified secondary profile missing: %+v", byID)
	}
	if secondary.Name != "Deathmatch stack" {
		t.Errorf("display metadata lost during composition")
	}
	wantReqs := []struct {
		id      string
		version string
	}{
		{"mods:csdm", ""},
		{"mods:csdm_epilepsy", "2.1.0"},
		{"rehlds", ""},
	}
	if len(secondary.Requirements) != len(wantReqs) {
		t.Fatalf("secondary requirements = %+v", secondary.Requirements)
	}
	for i, w := range wantReqs {
		got := secondary.Requirements[i]
		if got.ID != w.id || got.Version != w.version {
			t.Errorf("secondary requirement #%d = %+v, want %s@%s", i, got, w.id, w.version)
		}
	}
}
func TestComposeProfilesRejectsInvalidDeclarations(t *testing.T) {
	catalogs := []Catalog{
		{
			ID: "ext",
			Profiles: []Profile{
				{ID: "broken", Requirements: []ComponentRequirement{{ID: "a"}, {ID: "a"}}},
			},
		},
	}
	_, err := ComposeProfiles(catalogs)
	if err == nil {
		t.Fatal("expected an error for a profile with duplicate requirements")
	}
	if !strings.Contains(err.Error(), `duplicate component requirement "a"`) {
		t.Errorf("error must name the bad requirement, got %q", err)
	}
}
