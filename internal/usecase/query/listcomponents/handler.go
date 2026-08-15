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

// Handle executes the query.
func (h *Handler) Handle(_ Query) []entity.Component {
	components := h.catalog.List()
	slog.Debug("listing components", "count", len(components))
	return components
}

// Catalogs returns the source catalogs composed into the effective catalog,
// in composition order (the primary catalog first).
func (h *Handler) Catalogs() []entity.Catalog {
	return h.catalog.Catalogs()
}
