package getplan

import "github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"

// Query requests an explicit download/install plan for the selected components.
// TargetOS is optional; an empty value includes every source of every OS (the
// "download everything" mode).
type Query struct {
	Components []entity.Component
	TargetOS   entity.OS
}
