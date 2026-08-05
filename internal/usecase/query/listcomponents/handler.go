package listcomponents

import (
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
	return h.catalog.List()
}
