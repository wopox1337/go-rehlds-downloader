package getrelease

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// Handler resolves the latest GitHub release for a component.
type Handler struct {
	releases port.ReleaseRepository
}

// NewHandler creates a GetLatestRelease query handler.
func NewHandler(releases port.ReleaseRepository) *Handler {
	return &Handler{releases: releases}
}

// Handle executes the query.
// When the query carries an explicit Source it is resolved as-is; otherwise
// the source matching TargetOS (or the component's first supported OS) is
// selected. The chosen source is passed to the ReleaseRepository together with
// the component.
func (h *Handler) Handle(ctx context.Context, q Query) (entity.Release, error) {
	slog.Debug("resolving release", "component", q.Component.ID, "target_os", q.TargetOS, "version", q.Version)

	source := q.Source
	if source.URL == "" {
		targetOS := q.TargetOS
		if targetOS == "" {
			targetOS = q.Component.EffectiveOS(entity.OSLinux)
		}
		sources := q.Component.ActiveSources(targetOS)
		if len(sources) == 0 {
			err := fmt.Errorf("%w: %s (%s)", entity.ErrNoActiveSources, q.Component.ID, targetOS)
			slog.Error("failed to resolve release", "component", q.Component.ID, "error", err)
			return entity.Release{}, err
		}
		source = sources[0]
	}

	// A clean base defaults to the explicit public tag, never GitHub's
	// mutable "latest" pointer (which can refer to steam_legacy).
	if q.Component.IsServerBase() && q.Version == "" {
		q.Version = "public"
	}
	if q.Version != "" {
		tag := q.Component.ResolveReleaseTag(q.Version)
		if tag == "" {
			return entity.Release{}, fmt.Errorf("%w: component %s has no provider tag for version %s",
				entity.ErrVersionNotFound, q.Component.ID, q.Version)
		}
		release, err := h.releases.GetReleaseByTag(ctx, q.Component, source, tag)
		if err != nil {
			slog.Error("failed to resolve release by tag", "component", q.Component.ID, "tag", tag, "error", err)
			return entity.Release{}, fmt.Errorf("get release %s@%s: %w", q.Component.Name, tag, err)
		}
		return release, nil
	}

	release, err := h.releases.GetLatestRelease(ctx, q.Component, source)
	if err != nil {
		slog.Error("failed to resolve release", "component", q.Component.ID, "error", err)
		return entity.Release{}, fmt.Errorf("get latest release for %s: %w", q.Component.Name, err)
	}
	return release, nil
}
