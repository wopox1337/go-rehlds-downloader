package getrelease

import "github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"

// Query requests the latest release for a component.
type Query struct {
	Component entity.Component
}
