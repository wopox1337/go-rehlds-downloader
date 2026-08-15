package port

import (
	"context"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// Installer executes a declarative entity.InstallPlan against the target
// filesystem. Install runs the plan operations in order; extract operations
// read from entity.InstallContext.ArchivePath.
type Installer interface {
	Install(ctx context.Context, plan entity.InstallPlan, ictx entity.InstallContext) error
}
