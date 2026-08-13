package installer

import (
	"context"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// Adapter implements port.Installer by delegating to package-level functions.
type Adapter struct{}

func NewAdapter() port.Installer { return &Adapter{} }

func (a *Adapter) ApplyInstallMappings(ctx context.Context, bc entity.BuildContext, comp entity.Component, archivePath string) error {
	return ApplyInstallMappings(ctx, bc, comp, archivePath)
}
