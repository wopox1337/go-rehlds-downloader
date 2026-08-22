package entity

import (
	"strings"
	"testing"
)

func TestProfileValidate(t *testing.T) {
	tests := []struct {
		name    string
		profile Profile
		wantErr string // empty = valid
	}{
		{
			name: "valid profile",
			profile: Profile{
				ID:   "full",
				Name: "Full stack",
				Requirements: []ComponentRequirement{
					{ID: "rehlds"},
					{ID: "regamedll", Version: "5.28.0.756"},
					{ID: "metamod_r", Constraint: "^2.0.0"},
				},
			},
		},
		{
			name:    "empty id",
			profile: Profile{Requirements: []ComponentRequirement{{ID: "rehlds"}}},
			wantErr: "profile without an id",
		},
		{
			name:    "blank id",
			profile: Profile{ID: "  ", Requirements: []ComponentRequirement{{ID: "rehlds"}}},
			wantErr: "profile without an id",
		},
		{
			name:    "no requirements",
			profile: Profile{ID: "empty"},
			wantErr: `profile "empty" has no component requirements`,
		},
		{
			name: "requirement without id",
			profile: Profile{
				ID:           "full",
				Requirements: []ComponentRequirement{{Version: "1.0"}},
			},
			wantErr: `profile "full" requirement #0: requirement has an empty component id`,
		},
		{
			name: "version and constraint together",
			profile: Profile{
				ID: "full",
				Requirements: []ComponentRequirement{
					{ID: "rehlds", Version: "3.14.0.857", Constraint: "^3.0.0"},
				},
			},
			wantErr: `component "rehlds" declares both an exact version "3.14.0.857" and a constraint "^3.0.0"`,
		},
		{
			name: "duplicate requirement",
			profile: Profile{
				ID: "full",
				Requirements: []ComponentRequirement{
					{ID: "rehlds"},
					{ID: "reapi"},
					{ID: "rehlds", Version: "3.13.0.788"},
				},
			},
			wantErr: `profile "full" declares duplicate component requirement "rehlds"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.profile.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("expected valid, got error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q must contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestProfileDisplayName(t *testing.T) {
	p := Profile{ID: "csdm"}
	if got := p.DisplayName(); got != "csdm" {
		t.Errorf("DisplayName() = %q, want csdm", got)
	}
	p.Name = "CSDM stack"
	if got := p.DisplayName(); got != "CSDM stack" {
		t.Errorf("DisplayName() = %q, want the declared name", got)
	}
}

func TestProfilesValidate(t *testing.T) {
	valid := Profiles{
		{ID: "minimal", Requirements: []ComponentRequirement{{ID: "rehlds"}}},
		{ID: "full", Requirements: []ComponentRequirement{{ID: "rehlds"}, {ID: "amxmodx"}}},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid profiles, got error: %v", err)
	}

	err := Profiles{{}}.Validate()
	if err == nil || !strings.Contains(err.Error(), "profile without an id") {
		t.Errorf("empty profile must fail validation, got %v", err)
	}

	dup := Profiles{
		{ID: "full", Requirements: []ComponentRequirement{{ID: "rehlds"}}},
		{ID: "full", Requirements: []ComponentRequirement{{ID: "reapi"}}},
	}
	err = dup.Validate()
	if err == nil {
		t.Fatal("expected an error for duplicate profile ids")
	}
	if !strings.Contains(err.Error(), `duplicate profile id "full"`) {
		t.Errorf("error %q must name the duplicate profile id", err)
	}
}

func TestProfilesNilIsValid(t *testing.T) {
	var profiles Profiles
	if err := profiles.Validate(); err != nil {
		t.Errorf("nil profiles must be valid, got error: %v", err)
	}
}
