package getplan

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
	"golang.org/x/sync/errgroup"
)

// Handler resolves releases and selects artifacts for the requested components,
// producing an immutable plan that later phases (download, verify, install)
// consume. Resolution is the only network-touching step and is kept apart from
// filesystem mutation so the plan can also feed dry-run and preview flows.
type Handler struct {
	getRelease *getrelease.Handler
}

// NewHandler creates a BuildPlan query handler.
func NewHandler(getRelease *getrelease.Handler) *Handler {
	return &Handler{getRelease: getRelease}
}

// Handle builds the plan in the exact component order of the query, with the
// sources of each component in catalog order. Release resolution for every
// source runs concurrently (network I/O), but the produced plan preserves
// deterministic ordering; failures are recorded per source/component instead of
// aborting the whole run.
func (h *Handler) Handle(ctx context.Context, q Query) (entity.DownloadPlan, error) {
	if len(q.Components) == 0 {
		slog.Warn("plan query received no components")
		return entity.DownloadPlan{}, entity.ErrNoComponents
	}

	plan := entity.DownloadPlan{Components: make([]entity.ComponentPlan, len(q.Components))}
	for i, comp := range q.Components {
		plan.Components[i].Component = comp
	}

	target := entity.Target{Game: q.TargetGame, Platform: q.TargetOS}
	gameNames := entity.GameNames([]entity.Game{q.TargetGame})

	g, gctx := errgroup.WithContext(ctx)
	for i := range plan.Components {
		idx := i
		g.Go(func() error {
			cp := &plan.Components[idx]
			if !cp.Component.CompatibleWithTarget(target) {
				reason := cp.Component.IncompatibleReason(target, gameNames)
				err := fmt.Errorf("%w: %s (%s)", entity.ErrIncompatibleTarget, cp.Component.ID, reason)
				slog.Error("component is not compatible with the target", "component", cp.Component.ID, "target", target.Describe(), "reason", reason)
				cp.Err = err
				return nil
			}
			sources := cp.Component.ActiveSources(q.TargetOS)
			if len(sources) == 0 {
				err := fmt.Errorf("%w: %s (%s)", entity.ErrNoActiveSources, cp.Component.ID, displayOS(q.TargetOS))
				slog.Error("component has no active sources", "component", cp.Component.ID, "target_os", displayOS(q.TargetOS), "error", err)
				cp.Err = err
				return nil
			}

			for _, src := range sources {
				artifact, err := h.resolveArtifact(gctx, cp.Component, src, q.TargetOS)
				if err != nil {
					slog.Error("artifact resolution failed", "component", cp.Component.ID, "source", entity.SourceKeyFor(cp.Component.ID, src), "error", err)
					cp.Failures = append(cp.Failures, entity.SourceFailure{Source: src, Err: err})
					continue
				}
				cp.Artifacts = append(cp.Artifacts, artifact)
			}
			slog.Info("component plan resolved", "component", cp.Component.ID, "artifacts", len(cp.Artifacts), "failures", len(cp.Failures))
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return entity.DownloadPlan{}, err
	}
	return plan, nil
}

// resolveArtifact resolves the release of one source and selects the concrete
// asset to download, returning it as an Artifact.
func (h *Handler) resolveArtifact(ctx context.Context, component entity.Component, src entity.ComponentSource, targetOS entity.OS) (entity.Artifact, error) {
	sourceID := entity.SourceKeyFor(component.ID, src)
	slog.Info("resolving release for component source", "component", component.ID, "source", sourceID)

	release, err := h.getRelease.Handle(ctx, getrelease.Query{Component: component, Source: src})
	if err != nil {
		return entity.Artifact{}, fmt.Errorf("resolve release: %w", err)
	}
	slog.Debug("release resolved", "component", component.ID, "source", sourceID, "tag", release.TagName, "assets", len(release.Assets))

	pattern, err := src.RenderAssetPattern(targetOS)
	if err != nil {
		return entity.Artifact{}, fmt.Errorf("render asset pattern: %w", err)
	}
	asset, ok := release.SelectAsset(pattern)
	if !ok {
		return entity.Artifact{}, fmt.Errorf("%w: %s", entity.ErrNoBinaryAsset, release.TagName)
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
	return entity.Artifact{
		Source:  src,
		Name:    asset.Name,
		URL:     asset.BrowserDownloadURL,
		Size:    asset.Size,
		Version: release.TagName,
		OS:      artifactOS,
	}, nil
}

// displayOS renders a target OS for logs and errors; an empty value (the
// "download everything" mode) is shown as "all".
func displayOS(os entity.OS) string {
	if os == "" {
		return "all"
	}
	return string(os)
}
