package download

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
	"golang.org/x/sync/errgroup"
)

// Handler orchestrates parallel component downloads.
type Handler struct {
	getRelease *getrelease.Handler
	storage    port.FileStorage
}

// NewHandler creates a DownloadComponents command handler.
func NewHandler(getRelease *getrelease.Handler, storage port.FileStorage) *Handler {
	return &Handler{getRelease: getRelease, storage: storage}
}

// Handle downloads all components concurrently and returns per-component results.
func (h *Handler) Handle(ctx context.Context, cmd Command) ([]Result, error) {
	if len(cmd.Components) == 0 {
		slog.Warn("download command received no components")
		return nil, fmt.Errorf("no components selected")
	}

	results := make([]Result, len(cmd.Components))
	g, ctx := errgroup.WithContext(ctx)

	for i, component := range cmd.Components {
		results[i].Component = component
		g.Go(func() error {
			slog.Info("resolving release for component", "component", component.ID)
			release, err := h.getRelease.Handle(ctx, getrelease.Query{Component: component})
			if err != nil {
				slog.Error("release resolution failed", "component", component.ID, "error", err)
				results[i].Err = err
				return err
			}

			asset, ok := release.PrimaryAsset()
			if !ok {
				slog.Error("no binary zip asset in release", "component", component.ID, "tag", release.TagName)
				results[i].Err = fmt.Errorf("%s: no binary zip asset found in release %s", component.Name, release.TagName)
				return results[i].Err
			}
			slog.Info("asset selected for download",
				"component", component.ID,
				"tag", release.TagName,
				"asset", asset.Name,
			)

			savedPath, err := h.storage.DownloadAsset(ctx, component, asset, cmd.Reporter)
			if err != nil {
				slog.Error("download failed", "component", component.ID, "asset", asset.Name, "error", err)
				results[i].Err = fmt.Errorf("%s: %w", component.Name, err)
				return results[i].Err
			}

			results[i] = Result{
				Component: component,
				Release:   release,
				Asset:     asset,
				SavedPath: savedPath,
			}
			slog.Info("component download complete", "component", component.ID, "saved_to", savedPath)
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return results, err
	}

	slog.Info("download run finished", "completed", len(results))
	return results, nil
}
