package source

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// Resolver routes a component source to the provider registered for its source
// kind (GitHub Release, direct HTTP, ...). Provider selection is kind-driven
// rather than URL-driven; URL classification is only a transitional fallback
// for sources that do not declare a kind (e.g. legacy user catalogs).
type Resolver struct {
	providers map[entity.SourceKind]port.ReleaseProvider
}

// NewResolver creates an empty resolver. Providers are attached via Register.
func NewResolver() *Resolver {
	return &Resolver{providers: make(map[entity.SourceKind]port.ReleaseProvider)}
}

// Register adds a provider for its Kind(). Registering an existing kind
// replaces the previous provider.
func (r *Resolver) Register(provider port.ReleaseProvider) {
	if r.providers == nil {
		r.providers = make(map[entity.SourceKind]port.ReleaseProvider)
	}
	r.providers[provider.Kind()] = provider
	slog.Debug("source provider registered", "kind", provider.Kind())
}

// GetLatestRelease implements port.ReleaseRepository by dispatching the source
// to the provider registered for its kind.
func (r *Resolver) GetLatestRelease(ctx context.Context, component entity.Component, source entity.ComponentSource) (entity.Release, error) {
	if source.URL == "" {
		return entity.Release{}, fmt.Errorf("component %s has no source URL defined", component.ID)
	}
	provider, err := r.providerFor(source)
	if err != nil {
		return entity.Release{}, err
	}
	return provider.GetLatestRelease(ctx, component, source)
}

// GetReleaseByTag implements port.ReleaseRepository by dispatching the source
// to the provider registered for its kind.
func (r *Resolver) GetReleaseByTag(ctx context.Context, component entity.Component, source entity.ComponentSource, tag string) (entity.Release, error) {
	if source.URL == "" {
		return entity.Release{}, fmt.Errorf("component %s has no source URL defined", component.ID)
	}
	provider, err := r.providerFor(source)
	if err != nil {
		return entity.Release{}, err
	}
	return provider.GetReleaseByTag(ctx, component, source, tag)
}

// providerFor selects the provider registered for the source kind, falling
// back to URL classification when the source does not declare one.
func (r *Resolver) providerFor(source entity.ComponentSource) (port.ReleaseProvider, error) {
	kind := source.Kind
	if kind == "" {
		kind = classifyURL(source.URL)
		slog.Debug("source kind inferred from URL", "url", source.URL, "kind", kind)
	}
	provider, ok := r.providers[kind]
	if !ok {
		return nil, fmt.Errorf("no provider registered for source kind %q (source %s)", kind, source.URL)
	}
	return provider, nil
}

var _ port.ReleaseRepository = (*Resolver)(nil)
var _ port.SourceResolver = (*Resolver)(nil)
