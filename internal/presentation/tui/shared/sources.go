package shared

import (
	"runtime"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// SourceRow pairs a component with one of its active sources for the target
// OS; multi-source components (e.g. per-OS or per-gamemod builds) expand into
// one row per source.
type SourceRow struct {
	Component entity.Component
	Source    entity.ComponentSource
}

// Label returns the display name of the row: the component name for
// single-source components, otherwise "Name (os:variant)".
func (r SourceRow) Label() string {
	label := r.Source.Label()
	if label == "" {
		return r.Component.Name
	}
	return r.Component.Name + " (" + label + ")"
}

// Key returns the stable per-source key used across TUI screens.
func (r SourceRow) Key() string {
	return SourceKey(r.Component.ID, r.Source)
}

// SourceKey returns a stable per-source key: the component ID for
// single-source components, otherwise "componentID:label".
func SourceKey(componentID string, src entity.ComponentSource) string {
	return entity.SourceKeyFor(componentID, src)
}

// ActiveSourceRows expands components into per-source rows for the target OS.
func ActiveSourceRows(components []entity.Component, targetOS entity.OS) []SourceRow {
	var rows []SourceRow
	for _, c := range components {
		for _, s := range c.ActiveSources(targetOS) {
			rows = append(rows, SourceRow{Component: c, Source: s})
		}
	}
	return rows
}

// EffectiveTargetOS returns the runtime OS, falling back to linux when the
// platform is not among the supported targets (e.g. testing on darwin).
func EffectiveTargetOS() entity.OS {
	switch runtime.GOOS {
	case "linux":
		return entity.OSLinux
	case "windows":
		return entity.OSWin32
	default:
		return entity.OSLinux
	}
}
