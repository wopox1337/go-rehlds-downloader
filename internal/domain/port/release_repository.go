package port

import (
	"context"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// ReleaseRepository fetches release metadata from a remote source.
type ReleaseRepository interface {
	GetLatestRelease(ctx context.Context, component entity.Component) (entity.Release, error)
}
