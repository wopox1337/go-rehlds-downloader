package patcher

import (
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// Adapter implements port.Patcher by delegating to package-level functions.
type Adapter struct{}

func NewAdapter() port.Patcher { return &Adapter{} }

func (a *Adapter) ApplyPatches(bc entity.BuildContext, comp entity.Component) error {
	return ApplyPatches(bc, comp)
}
