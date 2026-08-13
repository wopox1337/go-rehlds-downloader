package port

import (
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// Patcher applies config patches for components.
type Patcher interface {
	ApplyPatches(bc entity.BuildContext, comp entity.Component) error
}
