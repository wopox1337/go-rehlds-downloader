package port

import (
	"context"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// ReleaseRepository fetches release metadata for a concrete component source.
type ReleaseRepository interface {
	GetLatestRelease(ctx context.Context, component entity.Component, source entity.ComponentSource) (entity.Release, error)
}
