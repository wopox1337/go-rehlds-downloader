package getplan

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
	"golang.org/x/sync/errgroup"
)

// Handler resolves releases and selects artifacts for the requested components,
// producing an immutable plan that later phases (download, verify, install)
// consume. Resolution is the only network-touching step and is kept apart from
// filesystem mutation so the plan can also feed dry-run and preview flows.
type Handler struct {
	getRelease   *getrelease.Handler
	resolver     *entity.Resolver
	serverBase   port.ServerBaseCatalog
	amxxCache    port.VerifiedAMXXCache
	forceRefresh bool
}

// NewHandler creates a BuildPlan query handler. resolver is optional: when it
// is nil only the legacy component-list input (Query.Components) is available
// and a query carrying Requirements fails.
func NewHandler(getRelease *getrelease.Handler, resolver *entity.Resolver, serverBase ...port.ServerBaseCatalog) *Handler {
	h := &Handler{getRelease: getRelease, resolver: resolver}
	if len(serverBase) > 0 {
		h.serverBase = serverBase[0]
	}
	return h
}

// WithVerifiedAMXXCache configures fallback only for official build-series resolution.
func (h *Handler) WithVerifiedAMXXCache(cache port.VerifiedAMXXCache, forceRefresh bool) *Handler {
	h.amxxCache, h.forceRefresh = cache, forceRefresh
	return h
}

// Handle builds the plan from the query. Two inputs are supported:
//
//   - Query.Components (legacy): add-ons preserve the query order and no
//     version is resolved.
//   - Query.Requirements: the dependency resolver selects the concrete
//     versions and the transitive component set first; the plan then follows
//     the deterministic resolution order (dependencies before dependents) and
//     every component plan carries its selected version. A failed resolution
//     aborts the plan, so an unresolved or incompatible graph can never
//     produce a download/install plan.
//
// Release resolution for every source runs concurrently (network I/O), but the
// produced plan preserves deterministic ordering; failures are recorded per
// source/component instead of aborting the whole run. A selected server base
// precedes any add-ons and requires exactly one game and platform.
func (h *Handler) Handle(ctx context.Context, q Query) (entity.DownloadPlan, error) {
	if len(q.Requirements) > 0 {
		return h.handleRequirements(ctx, q)
	}
	return h.handleComponents(ctx, q)
}

// planComponent is one planned component together with the catalog version id
// the resolver selected for it ("" when no version was resolved).
type planComponent struct {
	component    entity.Component
	version      string
	dependencies []entity.ResolvedDependency
}

// handleComponents builds the plan for the legacy component-list input,
// preserving the query order.
func (h *Handler) handleComponents(ctx context.Context, q Query) (entity.DownloadPlan, error) {
	if len(q.Components) == 0 {
		slog.Warn("plan query received no components")
		return entity.DownloadPlan{}, entity.ErrNoComponents
	}
	// Resolve dependencies even on the legacy input path when assembling a
	// new base or when a directly selected component declares universal
	// requirements. Never let an unpinned add-on bypass dependency checks.
	if h.resolver != nil {
		for _, c := range q.Components {
			if c.IsServerBase() || len(c.Dependencies) > 0 {
				for _, item := range q.Components {
					q.Requirements = append(q.Requirements, entity.VersionRequirement{ID: item.ID})
				}
				return h.handleRequirements(ctx, q)
			}
		}
	}
	items := make([]planComponent, len(q.Components))
	for i, comp := range q.Components {
		items[i].component = comp
	}
	return h.buildPlan(ctx, q, items)
}

// handleRequirements resolves the explicit requirements through the resolver
// and builds the plan over the resolved graph, in resolution order. Resolution
// failures abort the plan so an unresolved or incompatible graph can never
// produce a download/install plan.
func (h *Handler) handleRequirements(ctx context.Context, q Query) (entity.DownloadPlan, error) {
	if h.resolver == nil {
		port.Observe(ctx, "dependency_error", 0, 1, 1)
		return entity.DownloadPlan{}, errors.New("dependency resolution is not available")
	}
	target := entity.Target{Game: q.TargetGame, Platform: q.TargetOS}
	started := time.Now()
	resolution, err := h.resolver.Resolve(entity.ResolutionRequest{Requirements: q.Requirements, Target: target})
	if err != nil {
		port.Observe(ctx, "dependency_error", time.Since(started), 1, 1)
		slog.Error("dependency resolution failed", "requirements", len(q.Requirements), "error", err)
		return entity.DownloadPlan{}, err
	}
	items := make([]planComponent, 0, len(resolution.Order))
	for _, id := range resolution.Order {
		comp, ok := h.resolver.Component(id)
		if !ok {
			continue
		}
		resolved := resolution.Components[id]
		items = append(items, planComponent{component: comp, version: resolved.Version, dependencies: resolved.Dependencies})
	}
	slog.Info("resolved component set", "components", len(items), "requirements", len(q.Requirements))
	return h.buildPlan(ctx, q, items)
}

// buildPlan resolves the artifacts of every planned component concurrently
// (network I/O) and assembles the plan in the given — already deterministic —
// component order.
func (h *Handler) buildPlan(ctx context.Context, q Query, items []planComponent) (entity.DownloadPlan, error) {
	versions := make(map[string]string, len(items))
	for _, item := range items {
		versions[item.component.ID] = item.version
	}
	if err := entity.ValidateEngineCombination(versions); err != nil {
		return entity.DownloadPlan{}, err
	}
	// The clean server owns the initial tree. Move it ahead of add-ons
	// without disturbing the add-ons' dependency ordering.
	for i, item := range items {
		if !item.component.IsServerBase() {
			continue
		}
		if q.TargetGame.ID == "" || (q.TargetOS != entity.OSLinux && q.TargetOS != entity.OSWin32) {
			return entity.DownloadPlan{}, fmt.Errorf("component %s requires one target game and one OS (use --game and --os)", item.component.ID)
		}
		if i != 0 && items[0].component.IsServerBase() {
			return entity.DownloadPlan{}, errors.New("select only one clean server base")
		}
		copy(items[1:i+1], items[:i])
		items[0] = item
	}
	if q.ModularBase && items[0].component.IsServerBase() {
		items = prioritizeModularOverlays(items)
	}
	plan := entity.DownloadPlan{Components: make([]entity.ComponentPlan, len(items))}
	target := entity.Target{Game: q.TargetGame, Platform: q.TargetOS}
	gameNames := entity.GameNames([]entity.Game{q.TargetGame})

	g, gctx := errgroup.WithContext(ctx)
	for i := range plan.Components {
		idx := i
		plan.Components[idx].Component = items[idx].component
		plan.Components[idx].Version = items[idx].version
		g.Go(func() error {
			cp := &plan.Components[idx]
			if !cp.Component.CompatibleWithTarget(target) {
				reason := cp.Component.IncompatibleReason(target, gameNames)
				err := fmt.Errorf("%w: %s (%s)", entity.ErrIncompatibleTarget, cp.Component.ID, reason)
				slog.Error("component is not compatible with the target", "component", cp.Component.ID, "target", target.Describe(), "reason", reason)
				cp.Err = err
				return nil
			}
			if cp.Component.IsServerBase() && q.ModularBase {
				if h.serverBase == nil {
					cp.Err = errors.New("GoldSrc component catalog is not available")
					return nil
				}
				branch := cp.Version
				if branch == "" {
					branch = "public"
				}
				cp.Version = branch
				cp.Artifacts, cp.Err = h.serverBase.Layers(gctx, branch, target)
				if cp.Err == nil && len(cp.Artifacts) == 0 {
					cp.Err = errors.New("no GoldSrc layers available for this target")
				}
				return nil
			}
			sources := cp.Component.ActiveSourcesForTarget(target)
			if len(sources) == 0 {
				err := fmt.Errorf("%w: %s (%s)", entity.ErrNoActiveSources, cp.Component.ID, displayOS(q.TargetOS))
				slog.Error("component has no active sources", "component", cp.Component.ID, "target_os", displayOS(q.TargetOS), "error", err)
				cp.Err = err
				return nil
			}

			lookup := h.runReleaseLookup()
			if h.planCachedAMXX(gctx, cp, sources, lookup) {
				return nil
			}
			for _, src := range sources {
				artifact, err := h.resolveArtifact(gctx, cp.Component, src, q.TargetOS, q.TargetGame, items[idx].version, lookup)
				if err != nil {
					slog.Error("artifact resolution failed", "component", cp.Component.ID, "source", entity.SourceKeyFor(cp.Component.ID, src), "error", err)
					cp.Failures = append(cp.Failures, entity.SourceFailure{Source: src, Err: err})
					continue
				}
				cp.Artifacts = append(cp.Artifacts, artifact)
			}
			slog.Info("component plan resolved", "component", cp.Component.ID, "version", cp.Version, "artifacts", len(cp.Artifacts), "failures", len(cp.Failures))
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return entity.DownloadPlan{}, err
	}
	return plan, nil
}

// prioritizeModularOverlays keeps the clean layers first, then replaces the
// engine and GameDLL ahead of unrelated add-ons. A declared prerequisite
// always wins over this presentation preference.
func prioritizeModularOverlays(items []planComponent) []planComponent {
	byID := make(map[string]planComponent, len(items))
	for _, item := range items {
		byID[item.component.ID] = item
	}
	order := make([]planComponent, 0, len(items))
	seen := make(map[string]bool, len(items))
	var add func(string)
	add = func(id string) {
		item, ok := byID[id]
		if !ok || seen[id] {
			return
		}
		seen[id] = true
		for _, dep := range item.dependencies {
			add(dep.ID)
		}
		order = append(order, item)
	}
	add(items[0].component.ID)
	add("rehlds")
	add("regamedll")
	for _, item := range items {
		add(item.component.ID)
	}
	return order
}

// resolveArtifact resolves the release of one source and selects the concrete
// asset to download, returning it as an Artifact. When version is non-empty,
// the specific release tagged with that version is fetched instead of the latest.
func (h *Handler) resolveArtifact(ctx context.Context, component entity.Component, src entity.ComponentSource, targetOS entity.OS, game entity.Game, version string, lookup releaseLookup) (result entity.Artifact, resultErr error) {
	ctx, endSpan := port.BeginSpan(ctx, "op_release_source", true)
	defer func() { endSpan(resultErr) }()
	sourceID := entity.SourceKeyFor(component.ID, src)
	slog.Info("resolving release for component source", "component", component.ID, "source", sourceID, "version", version)

	started := time.Now()
	release, err := lookup(ctx, getrelease.Query{Component: component, Source: src, Version: version})
	if err != nil {
		port.Observe(ctx, "release_lookup_error", time.Since(started), 1, 1)
		return entity.Artifact{}, fmt.Errorf("resolve release: %w", err)
	}
	slog.Debug("release resolved", "component", component.ID, "source", sourceID, "tag", release.TagName, "assets", len(release.Assets))

	if component.IsServerBase() {
		return resolveServerBase(component, src, targetOS, game, version, release)
	}
	pattern, err := src.RenderAssetPattern(targetOS)
	if err != nil {
		port.Observe(ctx, "asset_pattern_error", 0, 1, 1)
		return entity.Artifact{}, fmt.Errorf("render asset pattern: %w", err)
	}
	asset, ok := release.SelectAsset(pattern)
	if !ok {
		port.Observe(ctx, "asset_missing_error", 0, 1, 1)
		return entity.Artifact{}, fmt.Errorf("%w: %s", entity.ErrNoBinaryAsset, release.TagName)
	}

	digest := asset.Digest
	if src.SHA256 != "" {
		// The catalog pin applies even if the cached release predates it.
		digest = "sha256:" + src.SHA256
	}
	artifactOS := targetOS
	if src.OS != "" {
		artifactOS = src.OS
	}
	slog.Info("asset selected for plan",
		"component", component.ID,
		"source", sourceID,
		"tag", release.TagName,
		"asset", asset.Name,
	)
	a := entity.Artifact{
		Source:  src,
		Name:    asset.Name,
		URL:     asset.BrowserDownloadURL,
		Size:    asset.Size,
		Digest:  digest,
		Version: release.TagName,
		OS:      artifactOS,
	}
	if entity.OfficialAMXXSource(component, src) && !entity.VerifyAMXXArtifact(a, false) {
		err := fmt.Errorf("invalid official AMX Mod X asset metadata for %s (%s)", component.ID, release.TagName)
		return entity.Artifact{}, err
	}
	return a, nil
}

// planCachedAMXX may only substitute the last whole, verified bundle prior
// to previewing a plan. Archive-only failure cannot switch a previewed tag.
func (h *Handler) planCachedAMXX(ctx context.Context, cp *entity.ComponentPlan, sources []entity.ComponentSource, lookup releaseLookup) bool {
	if cp.Version != "" || len(sources) == 0 || h.forceRefresh {
		return false
	}
	for _, s := range sources {
		if !entity.OfficialAMXXSource(cp.Component, s) {
			return false
		}
	}
	_, cause := lookup(ctx, getrelease.Query{Component: cp.Component, Source: sources[0]})
	if ctx.Err() != nil || (!errors.Is(cause, entity.ErrGitHubRateLimited) && !errors.Is(cause, entity.ErrGitHubTransient)) {
		return false
	}
	if h.amxxCache != nil {
		artifacts, err := h.amxxCache.Latest(ctx, sources)
		if err == nil && len(artifacts) > 0 {
			for i := range artifacts {
				artifacts[i].LocalOnly = true
				artifacts[i].FallbackCause = cause
			}
			cp.Version, cp.Artifacts = artifacts[0].Version, artifacts
			return true
		}
	}
	cp.Err = fmt.Errorf("%w; no complete verified local AMX Mod X bundle for this selection", cause)
	return true
}

type releaseLookup func(context.Context, getrelease.Query) (entity.Release, error)

// runReleaseLookup keeps sources from the same GitHub build series on one
// release, even if a new build is published or the cache expires mid-plan.
func (h *Handler) runReleaseLookup() releaseLookup {
	type key struct{ url, series, version string }
	type outcome struct {
		release entity.Release
		err     error
	}
	snapshots := make(map[key]outcome)
	return func(ctx context.Context, q getrelease.Query) (entity.Release, error) {
		if q.Source.BuildSeries == "" {
			return h.getRelease.Handle(ctx, q)
		}
		k := key{q.Source.URL, q.Source.BuildSeries, q.Version}
		if result, ok := snapshots[k]; ok {
			return result.release, result.err
		}
		release, err := h.getRelease.Handle(ctx, q)
		snapshots[k] = outcome{release, err}
		return release, err
	}
}

// displayOS renders a target OS for logs and errors; an empty value (the
// "download everything" mode) is shown as "all".
func displayOS(os entity.OS) string {
	if os == "" {
		return "all"
	}
	return string(os)
}
