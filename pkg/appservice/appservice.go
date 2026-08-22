// Package appservice exposes the downloader as an embeddable application
// service for other Go programs (bots, GitHub Actions, alternative CLIs).
//
// It is the stable public boundary of the application: the CLI and TUI are
// thin adapters over the same use cases, and this package lets external callers
// drive planning and installation without Cobra, Bubble Tea or terminal
// formatting. All methods are context-aware so a caller can cancel a job;
// results, progress events and errors are structured and machine-consumable.
//
// The service owns a single pre-wired application graph (catalog, source
// providers, cache, filesystem storage and installer). The graph is stateless
// between calls apart from the mutex-protected on-disk release cache, so one
// Service instance can safely serve concurrent jobs for independent callers.
//
// A minimal invocation:
//
//	svc, err := appservice.New(appservice.Options{})
//	if err != nil {
//		log.Fatal(err)
//	}
//	result, err := svc.Install(ctx, appservice.InstallRequest{
//		ComponentIDs: []string{"rehlds", "reapi"},
//		TargetOS:     "linux",
//	}, func(ev appservice.ProgressEvent) {
//		fmt.Println(ev.SourceID, ev.Downloaded, ev.Total, ev.Status)
//	})
package appservice

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/resolve"
)

// Options configures the embedded application service. Zero values select the
// same defaults as the CLI: no rate limit, a 1h release cache freshness window
// and the GITHUB_TOKEN environment variable when GitHubToken is empty.
type Options struct {
	CacheTTL             time.Duration
	ForceRefresh         bool
	RateLimitBytesPerSec int64
	GitHubToken          string
	// Catalogs are additional component catalog sources (local YAML paths or
	// HTTPS URLs) composed on top of the default catalog. Their components are
	// catalog-qualified ("catalogID:componentID"); see ListComponents. Empty
	// uses the default catalog alone.
	Catalogs []string
}

// Service is the embeddable application facade. Create one with New; every
// method takes a context.Context for cancellation and returns structured types.
type Service struct {
	application *app.Application
}

// New wires the application graph and returns the public service facade. It
// loads the component catalog (embedded components.yaml, or the user-managed
// file beside the executable, plus any catalogs in opts.Catalogs) and
// registers the GitHub and direct HTTP source providers. Logs go to the
// process-wide slog default logger.
func New(opts Options) (*Service, error) {
	application, err := app.New(app.Options{
		CacheTTL:             opts.CacheTTL,
		ForceRefresh:         opts.ForceRefresh,
		RateLimitBytesPerSec: opts.RateLimitBytesPerSec,
		GitHubToken:          opts.GitHubToken,
		Catalogs:             opts.Catalogs,
	})
	if err != nil {
		return nil, fmt.Errorf("appservice: init application: %w", err)
	}
	return &Service{application: application}, nil
}

// DefaultOutputPath returns the runtime-owned default staging directory. It is
// application configuration (not component metadata); override it per run via
// InstallRequest.OutputPath.
func (s *Service) DefaultOutputPath() string {
	return s.application.DefaultOutPath()
}

// ListComponents returns every component of the catalog in catalog order.
func (s *Service) ListComponents(ctx context.Context) ([]Component, error) {
	components := s.application.Catalog.Handle(listcomponents.Query{})
	slog.Debug("appservice: listing components", "count", len(components))
	out := make([]Component, 0, len(components))
	for _, c := range components {
		out = append(out, fromComponent(c))
	}
	return out, nil
}

// ListCatalogs returns the source catalogs composed into the effective
// catalog, in composition order (primary first). The primary catalog uses bare
// component IDs; every secondary catalog qualifies its IDs with Catalog.ID.
func (s *Service) ListCatalogs(ctx context.Context) ([]Catalog, error) {
	catalogs := s.application.Catalog.Catalogs()
	slog.Debug("appservice: listing catalogs", "count", len(catalogs))
	out := make([]Catalog, 0, len(catalogs))
	for _, c := range catalogs {
		out = append(out, fromCatalog(c))
	}
	return out, nil
}

// ListGames returns the target games the catalog knows how to install for, in
// declaration order. The returned Game.ID values are what PlanRequest/
// InstallRequest.TargetGame and Target.GameID accept.
func (s *Service) ListGames(ctx context.Context) ([]Game, error) {
	games := s.application.Catalog.Games()
	slog.Debug("appservice: listing games", "count", len(games))
	out := make([]Game, 0, len(games))
	for _, g := range games {
		out = append(out, fromGame(g))
	}
	return out, nil
}

// ListComponentsForTarget returns every component of the catalog paired with
// its compatibility against a target, so frontends can render unavailable
// components as disabled instead of silently skipping them. When Target is
// empty every component is compatible.
func (s *Service) ListComponentsForTarget(ctx context.Context, t Target) ([]ComponentAvailability, error) {
	targetGame, err := s.normalizeTargetGame(t.GameID)
	if err != nil {
		return nil, err
	}
	targetOS, err := normalizeTargetOS(t.Platform)
	if err != nil {
		return nil, err
	}
	target := entity.Target{Game: targetGame, Platform: targetOS}
	gameNames := entity.GameNames([]entity.Game{targetGame})
	components := s.application.Catalog.Handle(listcomponents.Query{})
	slog.Debug("appservice: listing component availability", "count", len(components), "target", target.Describe())
	out := make([]ComponentAvailability, 0, len(components))
	for _, c := range components {
		avail := ComponentAvailability{
			Component:  fromComponent(c),
			Compatible: true,
		}
		if !c.CompatibleWithTarget(target) {
			avail.Compatible = false
			avail.IncompatibilityReason = c.IncompatibleReason(target, gameNames)
		}
		out = append(out, avail)
	}
	return out, nil
}

// GetRelease resolves the latest release of one component source so a caller
// can preview versions before planning or installing. Source optionally pins
// the exact source to resolve; otherwise the source matching TargetOS (or the
// component's first supported OS) is used.
type GetReleaseRequest struct {
	ComponentID string
	TargetOS    string
	Source      *Source
}

// GetRelease resolves the latest release of a component.
func (s *Service) GetRelease(ctx context.Context, req GetReleaseRequest) (Release, error) {
	component, err := s.lookupComponent(req.ComponentID)
	if err != nil {
		return Release{}, err
	}
	targetOS, err := normalizeTargetOS(req.TargetOS)
	if err != nil {
		return Release{}, err
	}
	query := getrelease.Query{Component: component, TargetOS: targetOS}
	if req.Source != nil {
		query.Source = toSource(*req.Source)
	}
	release, err := s.application.GetRelease.Handle(ctx, query)
	if err != nil {
		return Release{}, err
	}
	return fromRelease(release), nil
}

// Resolve resolves explicit version requirements against the catalog into a
// deterministic graph of concrete versions, including transitive dependencies.
// It is pure catalog/domain work — no network or filesystem access — so it is
// safe for preview, dry-run and audit flows. Each requirement is an id (bare or
// catalog-qualified) plus an optional exact version pin; TargetGame/TargetOS
// optionally filter by compatibility. The returned Resolution carries every
// resolved component with its selected version, its resolved dependencies and
// the install-friendly order (dependencies first). Cancelling ctx aborts the
// call. Failures are the typed resolver sentinels re-exported by this package
// (ErrUnknownComponent, ErrIncompatibleTarget, ErrVersionNotFound,
// ErrVersionYanked, ErrUnsatisfiable, ErrDependencyCycle).
func (s *Service) Resolve(ctx context.Context, req ResolveRequest) (Resolution, error) {
	if len(req.Requirements) == 0 {
		return Resolution{}, ErrNoComponents
	}
	targetGame, err := s.normalizeTargetGame(req.TargetGame)
	if err != nil {
		return Resolution{}, err
	}
	targetOS, err := normalizeTargetOS(req.TargetOS)
	if err != nil {
		return Resolution{}, err
	}
	requirements, err := validateRequirements(req.Requirements)
	if err != nil {
		return Resolution{}, err
	}
	res, err := s.application.Resolve.Handle(ctx, resolve.Query{
		Requirements: requirements,
		Target:       entity.Target{Game: targetGame, Platform: targetOS},
	})
	if err != nil {
		return Resolution{}, err
	}
	slog.Debug("appservice: resolved dependency graph", "components", len(res.Components))
	return fromResolution(res), nil
}

// Plan resolves releases and selects artifacts for the requested components,
// producing the immutable plan that an Install run would execute. It makes
// network calls but never touches the filesystem, so it can feed dry-run and
// preview flows. A component that is not compatible with the request target
// (TargetOS/TargetGame) is rejected with ErrIncompatibleTarget.
func (s *Service) Plan(ctx context.Context, req PlanRequest) (Plan, error) {
	if len(req.ComponentIDs) == 0 && len(req.Requirements) == 0 {
		return Plan{}, ErrNoComponents
	}
	targetGame, err := s.normalizeTargetGame(req.TargetGame)
	if err != nil {
		return Plan{}, err
	}
	targetOS, err := normalizeTargetOS(req.TargetOS)
	if err != nil {
		return Plan{}, err
	}
	if len(req.Requirements) > 0 {
		requirements, err := validateRequirements(req.Requirements)
		if err != nil {
			return Plan{}, err
		}
		plan, err := s.application.Plan.Handle(ctx, getplan.Query{
			Requirements: requirements,
			TargetOS:     targetOS,
			TargetGame:   targetGame,
		})
		if err != nil {
			return Plan{}, err
		}
		return fromPlan(plan), nil
	}
	components, err := s.lookupComponents(req.ComponentIDs)
	if err != nil {
		return Plan{}, err
	}
	if err := validateTargetCompatibility(components, entity.Target{Game: targetGame, Platform: targetOS}); err != nil {
		return Plan{}, err
	}
	plan, err := s.application.Plan.Handle(ctx, getplan.Query{Components: components, TargetOS: targetOS, TargetGame: targetGame})
	if err != nil {
		return Plan{}, err
	}
	return fromPlan(plan), nil
}

// Install runs the full download+install pipeline for the requested components
// and reports progress through reporter. Cancelling ctx stops in-flight
// downloads and aborts installation. Per-component/archive failures are
// reported in the returned InstallResult (see InstallResult.Err). A component
// that is not compatible with the request target (TargetOS/TargetGame) is
// rejected up front with ErrIncompatibleTarget.
func (s *Service) Install(ctx context.Context, req InstallRequest, reporter ProgressReporter) (InstallResult, error) {
	if len(req.ComponentIDs) == 0 && len(req.Requirements) == 0 {
		return InstallResult{}, ErrNoComponents
	}
	targetGame, err := s.normalizeTargetGame(req.TargetGame)
	if err != nil {
		return InstallResult{}, err
	}
	targetOS, err := normalizeTargetOS(req.TargetOS)
	if err != nil {
		return InstallResult{}, err
	}
	command := download.Command{
		TargetOS:         targetOS,
		TargetGame:       targetGame,
		Reporter:         wrapReporter(reporter),
		PreserveArchives: req.PreserveArchives,
		OutputDir:        req.OutputPath,
	}
	if len(req.Requirements) > 0 {
		requirements, err := validateRequirements(req.Requirements)
		if err != nil {
			return InstallResult{}, err
		}
		command.Requirements = requirements
	} else {
		components, err := s.lookupComponents(req.ComponentIDs)
		if err != nil {
			return InstallResult{}, err
		}
		if err := validateTargetCompatibility(components, entity.Target{Game: targetGame, Platform: targetOS}); err != nil {
			return InstallResult{}, err
		}
		command.Components = components
	}
	results, err := s.application.Download.Handle(ctx, command)
	if err != nil {
		return InstallResult{}, err
	}
	return fromResults(results), nil
}

// lookupComponent returns the catalog entry for one component ID.
func (s *Service) lookupComponent(id string) (entity.Component, error) {
	components := s.application.Catalog.Handle(listcomponents.Query{})
	id = strings.TrimSpace(id)
	for _, c := range components {
		if c.ID == id {
			return c, nil
		}
	}
	return entity.Component{}, fmt.Errorf("%w: %s", ErrComponentNotFound, id)
}

// lookupComponents resolves component IDs to catalog entries, preserving the
// request order.
func (s *Service) lookupComponents(ids []string) ([]entity.Component, error) {
	components := s.application.Catalog.Handle(listcomponents.Query{})
	known := make(map[string]entity.Component, len(components))
	for _, c := range components {
		known[c.ID] = c
	}
	out := make([]entity.Component, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		c, ok := known[id]
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrComponentNotFound, id)
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		return nil, ErrNoComponents
	}
	return out, nil
}

// validateRequirements canonicalizes a request's resolve requirements:
// whitespace is trimmed from ids and blank ids are rejected. It returns the
// entity requirements the resolver consumes.
func validateRequirements(rs []ResolveRequirement) ([]entity.VersionRequirement, error) {
	out := make([]entity.VersionRequirement, 0, len(rs))
	for i, r := range rs {
		id := strings.TrimSpace(r.ID)
		if id == "" {
			return nil, fmt.Errorf("requirement #%d has an empty component id", i)
		}
		out = append(out, entity.VersionRequirement{ID: id, Version: r.Version, Constraint: r.Constraint, Source: r.Source})
	}
	if len(out) == 0 {
		return nil, ErrNoComponents
	}
	return out, nil
}

// normalizeTargetOS validates and canonicalizes a target OS string: empty
// means every OS, and "windows" is accepted as an alias for "win32".
func normalizeTargetOS(raw string) (entity.OS, error) {
	switch strings.TrimSpace(strings.ToLower(raw)) {
	case "":
		return "", nil
	case "linux":
		return entity.OSLinux, nil
	case "win32", "windows":
		return entity.OSWin32, nil
	default:
		return "", fmt.Errorf("%w: %q (use linux, win32 or leave empty for every OS)", ErrInvalidTargetOS, raw)
	}
}

// normalizeTargetGame resolves a raw game id to its catalog entry. An empty
// value means "no game constraint". Unknown ids fail with ErrUnknownGame so
// callers can discover the valid ids via ListGames.
func (s *Service) normalizeTargetGame(raw string) (entity.Game, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return entity.Game{}, nil
	}
	for _, g := range s.application.Catalog.Games() {
		if g.ID == raw {
			return g, nil
		}
	}
	return entity.Game{}, fmt.Errorf("%w: %q (see ListGames for the known ids)", ErrUnknownGame, raw)
}

// validateTargetCompatibility rejects components that cannot be installed for
// the given target. It is the up-front guard behind ErrIncompatibleTarget:
// requesting an unavailable component is a request error, not a runtime one.
func validateTargetCompatibility(components []entity.Component, target entity.Target) error {
	gameNames := entity.GameNames([]entity.Game{target.Game})
	for _, c := range components {
		if !c.CompatibleWithTarget(target) {
			return fmt.Errorf("%w: %s (%s)", entity.ErrIncompatibleTarget, c.ID, c.IncompatibleReason(target, gameNames))
		}
	}
	return nil
}

// wrapReporter adapts the public ProgressReporter to the internal
// port.ProgressReporter signature.
func wrapReporter(r ProgressReporter) port.ProgressReporter {
	if r == nil {
		return nil
	}
	return func(sourceID string, downloaded, total int64, status string) {
		r(ProgressEvent{SourceID: sourceID, Downloaded: downloaded, Total: total, Status: status})
	}
}
