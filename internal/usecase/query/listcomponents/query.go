package listcomponents

import "github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"

// Query requests the component catalog. TargetGame and TargetOS are optional:
// when either is set, only components compatible with that target are
// returned (empty values mean "no constraint"). The TUI passes no target and
// computes per-component compatibility itself so it can render unavailable
// components as disabled rows.
type Query struct {
	TargetGame string
	TargetOS   entity.OS
}
