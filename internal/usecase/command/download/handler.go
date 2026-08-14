package download

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
	"golang.org/x/sync/errgroup"
)

// Handler orchestrates parallel component downloads.
type Handler struct {
	getRelease *getrelease.Handler
	storage    port.FileStorage
	installer  port.Installer
	patcher    port.Patcher
}

// NewHandler creates a DownloadComponents command handler.
func NewHandler(getRelease *getrelease.Handler, storage port.FileStorage, installer port.Installer, patcher port.Patcher) *Handler {
	return &Handler{getRelease: getRelease, storage: storage, installer: installer, patcher: patcher}
}

// Handle downloads all components concurrently and returns per-component
// results. Each component resolves and downloads every active source for the
// given target OS; an empty TargetOS downloads every source of every OS (the
// default "download everything" mode). Failures are tracked per archive so a
// partial run still yields useful per-component status.
func (h *Handler) Handle(ctx context.Context, cmd Command) ([]Result, error) {
	if len(cmd.Components) == 0 {
		slog.Warn("download command received no components")
		return nil, fmt.Errorf("no components selected")
	}

	results := make([]Result, len(cmd.Components))
	g, ctx := errgroup.WithContext(ctx)

	for idx, comp := range cmd.Components {
		// capture loop variables
		i := idx
		component := comp
		results[i].Component = component
		g.Go(func() error {
			sources := component.ActiveSources(cmd.TargetOS)
			if len(sources) == 0 {
				err := fmt.Errorf("no active sources for %s (%s)", component.ID, displayOS(cmd.TargetOS))
				slog.Error("component has no active sources", "component", component.ID, "target_os", displayOS(cmd.TargetOS), "error", err)
				results[i].Err = err
				return nil
			}

			for _, src := range sources {
				results[i].Archives = append(results[i].Archives, h.downloadSource(ctx, component, src, cmd))
			}
			for _, ar := range results[i].Archives {
				if ar.Err != nil {
					results[i].Err = ar.Err
					break
				}
			}
			slog.Info("component download complete", "component", component.ID, "archives", len(results[i].Archives), "err", results[i].Err)
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return results, err
	}

	slog.Info("download run finished", "completed", len(results))
	return results, nil
}

// downloadSource resolves and downloads a single source of a component,
// applying install mappings, config patches and archive cleanup afterwards.
func (h *Handler) downloadSource(ctx context.Context, component entity.Component, src entity.ComponentSource, cmd Command) ArchiveResult {
	sourceID := entity.SourceKeyFor(component.ID, src)
	slog.Info("resolving release for component source", "component", component.ID, "source", sourceID)

	ar := ArchiveResult{Source: src}
	release, err := h.getRelease.Handle(ctx, getrelease.Query{Component: component, Source: src})
	if err != nil {
		slog.Error("release resolution failed", "component", component.ID, "source", sourceID, "error", err)
		ar.Err = err
		return ar
	}
	ar.Release = release
	slog.Debug("release resolved", "component", component.ID, "source", sourceID, "tag", release.TagName, "assets", release.Assets)

	pattern, err := src.RenderAssetPattern(cmd.TargetOS)
	if err != nil {
		slog.Error("asset pattern render failed", "component", component.ID, "source", sourceID, "error", err)
		ar.Err = err
		return ar
	}
	asset, ok := release.SelectAsset(pattern)
	if !ok {
		err := fmt.Errorf("no binary zip asset found in release %s", release.TagName)
		slog.Error("no binary zip asset in release", "component", component.ID, "source", sourceID, "tag", release.TagName, "pattern", pattern)
		ar.Err = err
		return ar
	}
	ar.Asset = asset
	slog.Info("asset selected for download",
		"component", component.ID,
		"source", sourceID,
		"tag", release.TagName,
		"asset", asset.Name,
	)

	savedPath, err := h.storage.DownloadAsset(ctx, component, asset, sourceID, cmd.Reporter)
	if err != nil {
		slog.Error("download failed", "component", component.ID, "source", sourceID, "asset", asset.Name, "error", err)
		ar.Err = err
		return ar
	}
	ar.SavedPath = savedPath

	if err := h.postInstall(ctx, component, src, asset, savedPath, sourceID, cmd); err != nil {
		ar.Err = err
		return ar
	}

	if cmd.DeleteArchives {
		if err := os.Remove(savedPath); err != nil {
			slog.Error("failed to remove downloaded archive", "component", component.ID, "source", sourceID, "path", savedPath, "error", err)
			ar.Err = fmt.Errorf("delete downloaded archive %s: %w", savedPath, err)
		}
	}

	return ar
}

// postInstall applies install mappings and config patches for a downloaded
// archive and reports the progress states along the way.
func (h *Handler) postInstall(ctx context.Context, component entity.Component, src entity.ComponentSource, asset entity.Asset, savedPath, sourceID string, cmd Command) error {
	// After download, attempt to apply install mappings and config patches.
	// TargetDir is the directory where files are installed. By default the
	// tool assembles the final output inside <download_path>/dist/. An
	// OS-specific source installs with its own OS; a run without a target OS
	// (the "download everything" mode) installs every OS the component
	// declares so single archives that bundle both platforms land all their
	// builds (e.g. ReGameDLL's bin/linux32 and bin/win32) in dist/.
	installPath := component.DownloadPath
	if installPath == "" {
		installPath = filepath.Dir(savedPath)
	}
	if filepath.Base(installPath) != "dist" {
		installPath = filepath.Join(installPath, "dist")
	}

	installOSes := []entity.OS{cmd.TargetOS}
	if src.OS != "" {
		installOSes = []entity.OS{src.OS}
	}
	if installOSes[0] == "" {
		installOSes = component.SupportedOS
		if len(installOSes) == 0 {
			installOSes = []entity.OS{entity.OSLinux}
		}
	}

	if cmd.Reporter != nil {
		cmd.Reporter(sourceID, asset.Size, asset.Size, "Downloaded")
	}

	for _, targetOS := range installOSes {
		bc := entity.BuildContext{
			TargetDir:  installPath,
			TargetGame: "",
			TargetOS:   targetOS,
		}
		if len(component.Games) > 0 {
			bc.TargetGame = component.Games[0]
		}
		bc.GameDir = bc.TargetGame

		if h.installer != nil {
			if cmd.Reporter != nil {
				cmd.Reporter(sourceID, asset.Size, asset.Size, "Installing...")
			}
			if err := h.installer.ApplyInstallMappings(ctx, bc, component, savedPath); err != nil {
				slog.Error("installer failed", "component", component.ID, "source", sourceID, "target_os", targetOS, "error", err)
				if cmd.Reporter != nil {
					cmd.Reporter(sourceID, asset.Size, asset.Size, "Install failed")
				}
				return err
			}
			if cmd.Reporter != nil {
				cmd.Reporter(sourceID, asset.Size, asset.Size, "Installed")
			}
		}
		if h.patcher != nil {
			if cmd.Reporter != nil {
				cmd.Reporter(sourceID, asset.Size, asset.Size, "Patching...")
			}
			if err := h.patcher.ApplyPatches(bc, component); err != nil {
				slog.Error("patcher failed", "component", component.ID, "source", sourceID, "target_os", targetOS, "error", err)
				if cmd.Reporter != nil {
					cmd.Reporter(sourceID, asset.Size, asset.Size, "Patch failed")
				}
				return err
			}
			if cmd.Reporter != nil {
				cmd.Reporter(sourceID, asset.Size, asset.Size, "Patched")
			}
		}
	}
	return nil
}

// displayOS renders a target OS for logs and errors; an empty value (the
// "download everything" mode) is shown as "all".
func displayOS(os entity.OS) string {
	if os == "" {
		return "all"
	}
	return string(os)
}
