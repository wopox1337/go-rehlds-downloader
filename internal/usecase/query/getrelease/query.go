package getrelease

import "github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"

// Query requests the latest release for a component.
// TargetOS is optional and instructs the resolver to prefer sources that match
// the given OS (e.g. "linux", "win32"). Source optionally pins the exact
// source to resolve (used by multi-source download flows).
type Query struct {
	Component entity.Component
	TargetOS  entity.OS
	Source    entity.ComponentSource
	// Version optionally pins the exact release tag to fetch instead of the
	// latest release. An empty value (the default) resolves the latest release.
	Version string
}
