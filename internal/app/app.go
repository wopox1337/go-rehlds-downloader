package app

import (
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/cache"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/config"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/filesystem"
	githubclient "github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/github"
	installer "github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/installer"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/source"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
)

// Options configures application wiring.
type Options struct {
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

// Application wires infrastructure adapters with use case handlers.
type Application struct {
	Catalog        *listcomponents.Handler
	GetRelease     *getrelease.Handler
	Plan           *getplan.Handler
	Download       *download.Handler
	DefaultOutPath string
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
	getPlanHandler := getplan.NewHandler(getReleaseHandler)
	installerAdapter := installer.NewAdapter()
	downloadHandler := download.NewHandler(getPlanHandler, storage, installerAdapter)

	components := catalog.List()
	defaultOut := "./rehlds_output"
	if len(components) > 0 {
		defaultOut = components[0].DownloadPath
	}

	slog.Info("application initialized",
		"components", len(components),
		"default_output", defaultOut,
	)

	return &Application{
		Catalog:        listcomponents.NewHandler(catalog),
		GetRelease:     getReleaseHandler,
		Plan:           getPlanHandler,
		Download:       downloadHandler,
		DefaultOutPath: defaultOut,
	}, nil
}
