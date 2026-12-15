package getplan

import "github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"

// Query requests an explicit download/install plan for the selected components.
// TargetOS is optional; an empty value includes every source of every OS (the
// "download everything" mode). TargetGame is the target game; an empty value
// means any game. When a target is set, incompatible components are rejected
// before resolution instead of failing later at install time.
//
// Components and Requirements are two alternative inputs: Components selects
// components directly (legacy latest-only behavior), while Requirements
// resolves explicit version requirements through the dependency resolver first
// so the plan follows the deterministic resolved graph. When Requirements is
// set, Components is ignored.
type Query struct {
	Components []entity.Component
	// Requirements are explicit component requirements (ids plus optional
	// version pins) resolved through entity.Resolver before the plan is built.
	// The resolved component set — including transitive dependencies — drives
	// the plan: component order follows the resolution order (dependencies
	// first) and every component plan carries its selected version. Resolution
	// failures abort the plan, so an unresolved or incompatible graph can
	// never produce a download/install plan.
	Requirements []entity.VersionRequirement
	TargetOS     entity.OS
	TargetGame   entity.Game
	// ModularBase resolves the ordered GoldSrc layers instead of a legacy aggregate archive.
	ModularBase bool
}
