package port

import (
	"context"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// ProgressReporter receives download progress updates for a component.
// If status is non-empty, it represents a special final state such as
// "Skipped (cached)" and may be rendered instead of a progress indicator.
type ProgressReporter func(componentID string, downloaded, total int64, status string)

// FileStorage persists release assets to disk.
type FileStorage interface {
	DownloadAsset(
		ctx context.Context,
		component entity.Component,
		asset entity.Asset,
		reporter ProgressReporter,
	) (savedPath string, err error)
}
