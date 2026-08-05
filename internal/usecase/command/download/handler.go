package download

import (
	"context"
	"fmt"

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
		return nil, fmt.Errorf("no components selected")
	}

	results := make([]Result, len(cmd.Components))
	g, ctx := errgroup.WithContext(ctx)

	for i, component := range cmd.Components {
		g.Go(func() error {
			release, err := h.getRelease.Handle(ctx, getrelease.Query{Component: component})
			if err != nil {
				return err
			}

			asset, ok := release.PrimaryAsset()
			if !ok {
				return fmt.Errorf("%s: no binary zip asset found in release %s", component.Name, release.TagName)
			}

			savedPath, err := h.storage.DownloadAsset(ctx, component, asset, cmd.Reporter)
			if err != nil {
				return fmt.Errorf("%s: %w", component.Name, err)
			}

			results[i] = Result{
				Component: component,
				Release:   release,
				Asset:     asset,
				SavedPath: savedPath,
			}
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	return results, nil
}
