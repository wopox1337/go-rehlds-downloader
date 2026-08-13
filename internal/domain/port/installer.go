package port

import (
	"context"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// Installer applies install mappings extracted from component archives into the target filesystem.
type Installer interface {
	ApplyInstallMappings(ctx context.Context, bc entity.BuildContext, comp entity.Component, archivePath string) error
}
