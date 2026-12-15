package entity

import (
	"errors"
	"testing"
)

func TestEngineRequirements(t *testing.T) {
	target := Target{Game: Game{ID: "cstrike"}, Platform: OSLinux}
	for _, tc := range []struct {
		engine ServerEngine
		branch string
		count  int
	}{
		{EnginePublic, "public", 1},
		{EngineLegacy, "steam_legacy", 1},
		{EngineReHLDS, "steam_legacy", 2},
	} {
		got, err := tc.engine.EngineRequirements(target)
		if err != nil || len(got) != tc.count || got[0].ID != "hlds" || got[0].Version != tc.branch {
			t.Fatalf("%s: %#v %v", tc.engine, got, err)
		}
	}
	for _, bad := range []struct {
		engine ServerEngine
		target Target
	}{
		{EnginePublic, Target{}}, {"unknown", target},
	} {
		if _, err := bad.engine.EngineRequirements(bad.target); !errors.Is(err, ErrIncompatibleTarget) {
			t.Fatalf("got %v", err)
		}
	}
}

func TestValidateEngineCombination(t *testing.T) {
	for _, tc := range []struct {
		versions map[string]string
		invalid  bool
	}{
		{map[string]string{"hlds": "public", "rehlds": "version"}, true},
		{map[string]string{"hlds": "", "rehlds": "version"}, true},
		{map[string]string{"hlds": "steam_legacy", "rehlds": "version"}, false},
		{map[string]string{"hlds": "public"}, false},
		{map[string]string{"rehlds": "version"}, false},
	} {
		if err := ValidateEngineCombination(tc.versions); errors.Is(err, ErrIncompatibleTarget) != tc.invalid {
			t.Fatalf("versions %v: got %v", tc.versions, err)
		}
	}
}

func TestAMXXSourcesFollowTargetGame(t *testing.T) {
	c := Component{ID: "amxmodx", Sources: []ComponentSource{
		{OS: OSLinux, Variant: "base"}, {OS: OSLinux, Variant: "cstrike"},
		{OS: OSWin32, Variant: "base"}, {OS: OSWin32, Variant: "cstrike"},
	}}
	for _, tc := range []struct {
		game  string
		count int
	}{{"valve", 1}, {"cstrike", 2}, {"", 2}} {
		got := c.ActiveSourcesForTarget(Target{Game: Game{ID: tc.game}, Platform: OSLinux})
		if len(got) != tc.count || got[0].Variant != "base" {
			t.Fatalf("%s: %v", tc.game, got)
		}
	}
}
