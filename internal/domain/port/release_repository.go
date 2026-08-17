package port

import (
	"context"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// ReleaseRepository fetches release metadata for a concrete component source.
type ReleaseRepository interface {
	GetLatestRelease(ctx context.Context, component entity.Component, source entity.ComponentSource) (entity.Release, error)
	// GetReleaseByTag fetches a specific release identified by its tag name.
	GetReleaseByTag(ctx context.Context, component entity.Component, source entity.ComponentSource, tag string) (entity.Release, error)
}

// ReleaseProvider resolves release metadata for component sources of one
// concrete source kind (GitHub Release, direct HTTP, ...). Implementations are
// infrastructure adapters; the resolver dispatches to them by Kind().
type ReleaseProvider interface {
	ReleaseRepository
	// Kind returns the source kind handled by this provider.
	Kind() entity.SourceKind
}

// SourceResolver routes a component source to the provider registered for its
// source kind. Provider selection is kind-driven rather than URL-driven; URL
// inspection (if any) is only a transitional fallback for sources that do not
// declare a kind and stays isolated in infrastructure.
type SourceResolver interface {
	ReleaseRepository
	// Register adds a provider for its Kind(). Registering an existing kind
	// replaces the previous provider.
	Register(provider ReleaseProvider)
}
