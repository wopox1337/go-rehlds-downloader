package port

import (
	"context"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// VerifiedAMXXCache stores and restores whole official archive cohorts.
// Restore must recheck all staged bytes and return only a complete bundle.
type VerifiedAMXXCache interface {
	Latest(context.Context, []entity.ComponentSource) ([]entity.Artifact, error)
	Remember(context.Context, []entity.Artifact, []string) error
	Restore(context.Context, []entity.Artifact, string) ([]string, func(), error)
}
