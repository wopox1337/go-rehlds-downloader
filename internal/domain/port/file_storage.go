package port

import (
	"context"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// ProgressReporter receives download progress updates for a component.
type ProgressReporter func(componentID string, downloaded, total int64)

// FileStorage persists release assets to disk.
type FileStorage interface {
	DownloadAsset(
		ctx context.Context,
		component entity.Component,
		asset entity.Asset,
		reporter ProgressReporter,
	) (savedPath string, err error)
}
