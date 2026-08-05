package port

import "github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"

// ComponentCatalog provides the list of known downloadable components.
type ComponentCatalog interface {
	List() []entity.Component
	FindByID(id string) (entity.Component, bool)
}
