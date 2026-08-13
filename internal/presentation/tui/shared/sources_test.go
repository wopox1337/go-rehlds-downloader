package shared

import (
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestSourceRow_Label(t *testing.T) {
	multi := SourceRow{
		Component: entity.Component{Name: "AMX Mod X"},
		Source:    entity.ComponentSource{OS: entity.OSLinux, Variant: "base"},
	}
	if got := multi.Label(); got != "AMX Mod X (linux:base)" {
		t.Errorf("Label() = %q, want %q", got, "AMX Mod X (linux:base)")
	}

	single := SourceRow{Component: entity.Component{Name: "ReHLDS"}}
	if got := single.Label(); got != "ReHLDS" {
		t.Errorf("Label() = %q, want %q", got, "ReHLDS")
	}
}

func TestSourceKey(t *testing.T) {
	if got := SourceKey("amxmodx", entity.ComponentSource{OS: entity.OSLinux, Variant: "cstrike"}); got != "amxmodx:linux:cstrike" {
		t.Errorf("SourceKey = %q, want amxmodx:linux:cstrike", got)
	}
	if got := SourceKey("rehlds", entity.ComponentSource{}); got != "rehlds" {
		t.Errorf("SourceKey = %q, want rehlds", got)
	}
}

func TestActiveSourceRows(t *testing.T) {
	components := []entity.Component{
		{ID: "rehlds", Name: "ReHLDS", Sources: []entity.ComponentSource{{URL: "https://example.com/rehlds"}}},
		{
			ID:   "amxmodx",
			Name: "AMX Mod X",
			Sources: []entity.ComponentSource{
				{OS: entity.OSLinux, Variant: "base", URL: "l1"},
				{OS: entity.OSLinux, Variant: "cstrike", URL: "l2"},
				{OS: entity.OSWindows, Variant: "base", URL: "l3"},
			},
		},
	}

	rows := ActiveSourceRows(components, entity.OSLinux)
	if len(rows) != 3 {
		t.Fatalf("ActiveSourceRows(linux) len = %d, want 3", len(rows))
	}
	if rows[0].Key() != "rehlds" {
		t.Errorf("rows[0] key = %q, want rehlds", rows[0].Key())
	}
	if rows[1].Key() != "amxmodx:linux:base" {
		t.Errorf("rows[1] key = %q, want amxmodx:linux:base", rows[1].Key())
	}
	if rows[2].Key() != "amxmodx:linux:cstrike" {
		t.Errorf("rows[2] key = %q, want amxmodx:linux:cstrike", rows[2].Key())
	}

	winRows := ActiveSourceRows(components, entity.OSWindows)
	if len(winRows) != 2 {
		t.Fatalf("ActiveSourceRows(windows) len = %d, want 2", len(winRows))
	}
	if winRows[1].Key() != "amxmodx:windows:base" {
		t.Errorf("windows rows[1] key = %q, want amxmodx:windows:base", winRows[1].Key())
	}
}

func TestEffectiveTargetOS(t *testing.T) {
	os := EffectiveTargetOS()
	switch os {
	case entity.OSLinux, entity.OSWindows:
	default:
		t.Errorf("EffectiveTargetOS() = %q, want linux or windows", os)
	}
}
