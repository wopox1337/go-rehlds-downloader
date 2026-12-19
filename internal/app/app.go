package app

import (
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/cache"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/config"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/filesystem"
	githubclient "github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/github"
	installer "github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/installer"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/source"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/desire"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/resolve"
)

// Options configures application wiring.
type Options struct {
	OutputDir            string
	CacheTTL             time.Duration
	ForceRefresh         bool
	RateLimitBytesPerSec int64
	// GitHubToken authenticates GitHub API requests. When empty, the
	// GITHUB_TOKEN environment variable is used instead.
	GitHubToken string
	// Catalogs are additional component catalog sources (local YAML paths or
	// HTTPS URLs) composed on top of the default catalog. Their components are
	// catalog-qualified ("catalogID:componentID"). Empty uses the default
	// catalog alone.
	Catalogs []string
}

// DefaultOutPath is the runtime-owned default staging root. Downloaded
// archives are staged there and installed files are materialized under its
// dist/ subdirectory. It is application configuration, not component metadata:
// the CLI --output flag / appservice.InstallRequest.OutputPath override it.
func (a *Application) DefaultOutPath() string {
	if a.outputDir == "" {
		return download.DefaultOutputDir
	}
	return a.outputDir
}

// Application wires infrastructure adapters with use case handlers.
type Application struct {
	outputDir  string
	Catalog    *listcomponents.Handler
	GetRelease *getrelease.Handler
	Plan       *getplan.Handler
	Resolve    *resolve.Handler
	Download   *download.Handler
	// Desire derives the application-level desired-state request from a
	// validated manifest (merged requirements + target) without side effects.
	Desire *desire.Handler
	// Manifests loads and validates declarative environment manifests so
	// presentation layers and future manifest-driven use cases share one
	// loader implementation.
	Manifests port.ManifestLoader
}

// New builds the application dependency graph.
func New(opts Options) (*Application, error) {
	catalog, err := config.LoadCatalogs(opts.Catalogs, opts.CacheTTL, opts.ForceRefresh)
	if err != nil {
		slog.Error("failed to load component catalog", "error", err)
		return nil, fmt.Errorf("init catalog: %w", err)
	}

	token := opts.GitHubToken
	if token == "" {
		token = os.Getenv("GITHUB_TOKEN")
	}
	if token == "" {
		slog.Warn("GITHUB_TOKEN is not set; GitHub API rate limit is 60 req/h")
	} else {
		slog.Debug("using GITHUB_TOKEN for GitHub API")
	}
	// create a source resolver that dispatches each component source to the
	// provider registered for its kind (GitHub Releases, direct HTTP), then
	// wrap it in a release cache decorator.
	resolver := source.NewResolver()
	resolver.Register(githubclient.NewClient(token))
	resolver.Register(source.NewDirectClient())
	var releaseRepo port.ReleaseRepository = resolver
	// apply cache decorator
	ttl := opts.CacheTTL
	if ttl <= 0 {
		ttl = cache.DefaultTTL
	}
	releaseRepo = cache.NewReleaseCache(releaseRepo, ttl, opts.ForceRefresh)
	storage := filesystem.NewStorage(opts.RateLimitBytesPerSec)
	if opts.RateLimitBytesPerSec > 0 {
		slog.Info("download rate limit enabled", "bytes_per_sec", opts.RateLimitBytesPerSec)
	}

	getReleaseHandler := getrelease.NewHandler(releaseRepo)
	components := catalog.List()
	versionResolver, err := entity.NewResolver(components)
	if err != nil {
		slog.Error("failed to build component resolver", "error", err)
		return nil, fmt.Errorf("init resolver: %w", err)
	}
	// Modular tags are moving channels; never compare a current manifest to cached old asset metadata.
	amxxCache := filesystem.NewAMXXCache()
	getPlanHandler := getplan.NewHandler(getReleaseHandler, versionResolver, githubclient.NewServerBaseCatalog(resolver)).WithVerifiedAMXXCache(amxxCache, opts.ForceRefresh)
	resolveHandler := resolve.NewHandler(versionResolver)
	installerAdapter := installer.NewAdapter()
	downloadHandler := download.NewHandler(getPlanHandler, storage, installerAdapter).WithVerifiedAMXXCache(amxxCache, opts.ForceRefresh)

	application := &Application{
		outputDir:  opts.OutputDir,
		Catalog:    listcomponents.NewHandler(catalog),
		GetRelease: getReleaseHandler,
		Plan:       getPlanHandler,
		Resolve:    resolveHandler,
		Download:   downloadHandler,
		Desire:     desire.NewHandler(catalog),
		Manifests:  config.NewManifestLoader(),
	}
	slog.Info("application initialized", "components", len(components), "default_output", application.DefaultOutPath())
	return application, nil
}
