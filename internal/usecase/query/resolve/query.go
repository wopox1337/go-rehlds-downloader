package resolve

import "github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"

// Query requests deterministic dependency resolution over the catalog.
// Requirements are explicit component requirements (ids plus optional exact
// version pins); Target filters the resolvable components by game/platform
// compatibility. An empty Target applies no filter.
type Query struct {
	Requirements []entity.VersionRequirement
	Target       entity.Target
}
