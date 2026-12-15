package port

import (
	"context"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// ServerBaseCatalog resolves the verified layer sequence for one Steam branch and target.
type ServerBaseCatalog interface {
	Layers(context.Context, string, entity.Target) ([]entity.Artifact, error)
}
