package port

import "github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"

// ManifestLoader reads declarative environment manifest documents and returns
// them validated: a successfully returned Manifest has passed
// entity.Manifest.Validate. Schema/declarative problems are reported as errors
// wrapping entity.ErrInvalidManifest so callers can tell a bad document from a
// transport/IO failure.
type ManifestLoader interface {
	// LoadManifest reads the manifest document at path (local filesystem).
	LoadManifest(path string) (entity.Manifest, error)
	// ParseManifest decodes an in-memory manifest document.
	ParseManifest(contents []byte) (entity.Manifest, error)
}
