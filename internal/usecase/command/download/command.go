package download

import (
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// Command triggers parallel download of selected components.
type Command struct {
	Components []entity.Component
	Reporter   port.ProgressReporter
}

// Result holds the outcome of a single component download.
type Result struct {
	Component entity.Component
	Release   entity.Release
	Asset     entity.Asset
	SavedPath string
}
