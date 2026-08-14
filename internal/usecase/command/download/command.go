package download

import (
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// Command triggers parallel download of selected components.
type Command struct {
	Components       []entity.Component
	TargetOS         entity.OS
	Reporter         port.ProgressReporter
	PreserveArchives bool
}

// Result holds the outcome of a component download: one ArchiveResult per
// source (a component may expose multiple archives, e.g. per OS or variant).
// Err is non-nil when at least one archive failed, so a partially successful
// run can still report per-component status instead of dropping everything.
type Result struct {
	Component entity.Component
	Archives  []ArchiveResult
	Err       error
}

// ArchiveResult holds the outcome of a single source download.
type ArchiveResult struct {
	Source    entity.ComponentSource
	Release   entity.Release
	Asset     entity.Asset
	SavedPath string
	Err       error
}
