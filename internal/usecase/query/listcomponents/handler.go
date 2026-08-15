package listcomponents

import (
	"log/slog"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// Handler returns components from the catalog.
type Handler struct {
	catalog port.ComponentCatalog
}

// NewHandler creates a ListComponents query handler.
func NewHandler(catalog port.ComponentCatalog) *Handler {
	return &Handler{catalog: catalog}
}

// Handle executes the query. With a target game/platform set, only compatible
// components are returned (the CLI's --game/--os filtering); the TUI calls
// without a target to get the full catalog and marks incompatible rows itself.
func (h *Handler) Handle(q Query) []entity.Component {
	components := h.catalog.List()
	if q.TargetGame != "" || q.TargetOS != "" {
		target := entity.Target{Game: entity.Game{ID: q.TargetGame}, Platform: q.TargetOS}
		filtered := components[:0]
		for _, c := range components {
			if c.CompatibleWithTarget(target) {
				filtered = append(filtered, c)
			}
		}
		components = filtered
	}
	slog.Debug("listing components", "count", len(components))
	return components
}

// Games returns the effective target games of the composed catalog, in
// declaration order.
func (h *Handler) Games() []entity.Game {
	return h.catalog.Games()
}

// Catalogs returns the source catalogs composed into the effective catalog,
// in composition order (the primary catalog first).
func (h *Handler) Catalogs() []entity.Catalog {
	return h.catalog.Catalogs()
}
