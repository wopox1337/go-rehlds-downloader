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

// Result holds the outcome of a single component download. Err is non-nil
// when the component failed, so a partially successful run can still report
// per-component status instead of dropping everything on the first error.
type Result struct {
	Component entity.Component
	Release   entity.Release
	Asset     entity.Asset
	SavedPath string
	Err       error
}
