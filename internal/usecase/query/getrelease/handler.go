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
func (h *Handler) Handle(ctx context.Context, q Query) (entity.Release, error) {
	slog.Debug("resolving latest release", "component", q.Component.ID)
	release, err := h.releases.GetLatestRelease(ctx, q.Component)
	if err != nil {
		slog.Error("failed to resolve release", "component", q.Component.ID, "error", err)
		return entity.Release{}, fmt.Errorf("get latest release for %s: %w", q.Component.Name, err)
	}
	return release, nil
}
