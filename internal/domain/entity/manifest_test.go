package entity

import (
	"strings"
	"testing"
)

func validManifest() Manifest {
	return Manifest{
		SchemaVersion: ManifestSchemaVersion,
		Game:          "cstrike",
		Platform:      OSLinux,
		Profile:       "csdm",
		Components: []ComponentRequirement{
			{ID: "rehlds", Version: "3.14.0.857"},
			{ID: "amxmodx", Constraint: "^1.10.0"},
		},
	}
}

func TestManifestValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(m *Manifest)
		wantErr string // empty = valid
	}{
		{name: "valid full manifest"},
		{
			name: "minimal profile-only manifest",
			mutate: func(m *Manifest) {
				m.Components = nil
			},
		},
		{
			name: "components-only manifest",
			mutate: func(m *Manifest) {
				m.Profile = ""
			},
		},
		{
			name: "no target constraints",
			mutate: func(m *Manifest) {
				m.Game, m.Platform = "", ""
			},
		},
		{
			name:    "unsupported schema version",
			mutate:  func(m *Manifest) { m.SchemaVersion = 2 },
			wantErr: "unsupported manifest schema_version 2; this build supports 1",
		},
		{
			name:    "zero schema version",
			mutate:  func(m *Manifest) { m.SchemaVersion = 0 },
			wantErr: `missing schema_version; add "schema_version: 1"`,
		},
		{
			name:    "unknown platform",
			mutate:  func(m *Manifest) { m.Platform = "darwin" },
			wantErr: `unknown platform "darwin"; supported platforms: linux, win32`,
		},
		{
			name: "selects nothing",
			mutate: func(m *Manifest) {
				m.Profile, m.Components = "", nil
			},
			wantErr: "manifest selects nothing",
		},
		{
			name: "game id with whitespace",
			mutate: func(m *Manifest) {
				m.Game = " cstrike"
			},
			wantErr: "leading/trailing whitespace",
		},
		{
			name: "component without id",
			mutate: func(m *Manifest) {
				m.Components = []ComponentRequirement{{Version: "1.0"}}
			},
			wantErr: "component #0: requirement has an empty component id",
		},
		{
			name: "version and constraint together",
			mutate: func(m *Manifest) {
				m.Components = []ComponentRequirement{{ID: "rehlds", Version: "3.14", Constraint: "^3.0"}}
			},
			wantErr: `component "rehlds" declares both an exact version "3.14" and a constraint "^3.0"`,
		},
		{
			name: "duplicate component ids",
			mutate: func(m *Manifest) {
				m.Profile = ""
				m.Components = []ComponentRequirement{{ID: "rehlds"}, {ID: "reapi"}, {ID: "rehlds"}}
			},
			wantErr: `duplicate component "rehlds"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := validManifest()
			if tt.mutate != nil {
				tt.mutate(&m)
			}
			err := m.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("expected valid manifest, got error: %v", err)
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

func TestManifestTarget(t *testing.T) {
	tests := []struct {
		name string
		game string
		os   OS
		want Target
	}{
		{name: "full target", game: "cstrike", os: OSLinux, want: Target{Game: Game{ID: "cstrike"}, Platform: OSLinux}},
		{name: "no constraints", want: Target{}},
		{
			name: "game trims whitespace",
			game: "cstrike ",
			want: Target{Game: Game{ID: "cstrike"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := Manifest{SchemaVersion: ManifestSchemaVersion, Game: tt.game, Platform: tt.os, Profile: "csdm"}
			if got := m.Target(); got != tt.want {
				t.Errorf("Target() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
