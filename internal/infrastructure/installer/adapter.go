package installer

import (
	"context"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// Adapter implements port.Installer by delegating to the generic executor.
type Adapter struct{}

// NewAdapter creates the installer adapter used by the application graph.
func NewAdapter() port.Installer { return &Adapter{} }

// Install runs the given install plan against the install context.
func (a *Adapter) Install(ctx context.Context, plan entity.InstallPlan, ictx entity.InstallContext) error {
	return Execute(ctx, plan, ictx)
}
