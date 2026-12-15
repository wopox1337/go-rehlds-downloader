package entity

import "fmt"

// ServerEngine identifies the engine of a newly assembled server.
type ServerEngine string

const (
	EnginePublic ServerEngine = "hlds-public"
	EngineLegacy ServerEngine = "hlds-legacy"
	EngineReHLDS ServerEngine = "rehlds"
)

// EngineRequirements converts the engine choice into normal catalog
// components. No new standalone downloader command or component IDs are needed.
func (e ServerEngine) EngineRequirements(target Target) ([]VersionRequirement, error) {
	if target.Game.ID == "" || (target.Platform != OSLinux && target.Platform != OSWin32) {
		return nil, fmt.Errorf("%w: a server engine requires one game and one OS", ErrIncompatibleTarget)
	}
	switch e {
	case EnginePublic:
		return []VersionRequirement{{ID: "hlds", Version: "public"}}, nil
	case EngineLegacy:
		return []VersionRequirement{{ID: "hlds", Version: "steam_legacy"}}, nil
	case EngineReHLDS:
		return []VersionRequirement{{ID: "hlds", Version: "steam_legacy"}, {ID: "rehlds"}}, nil
	default:
		return nil, fmt.Errorf("%w: unknown engine %q (use hlds-public, hlds-legacy or rehlds)", ErrIncompatibleTarget, e)
	}
}

// ValidateEngineCombination checks the resolved graph before fetching anything.
// ReHLDS supports an original pre-anniversary HLDS base. Add-ons-only runs
// don't know the installed engine and retain their existing behavior.
func ValidateEngineCombination(versions map[string]string) error {
	branch, hasBase := versions["hlds"]
	_, hasReHLDS := versions["rehlds"]
	if hasBase && hasReHLDS && branch != "steam_legacy" {
		return fmt.Errorf("%w: ReHLDS needs the Steam Legacy base; select --engine rehlds or pin hlds@steam_legacy", ErrIncompatibleTarget)
	}
	if _, hasReGameDLL := versions["regamedll"]; hasBase && hasReGameDLL && !hasReHLDS {
		return fmt.Errorf("%w: a new server with ReGameDLL_CS requires the ReHLDS engine in this installer; select --engine rehlds", ErrIncompatibleTarget)
	}
	return nil
}
