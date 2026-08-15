package download

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
	"golang.org/x/sync/errgroup"
)

// Handler orchestrates component downloads against an explicit plan.
type Handler struct {
	getPlan   *getplan.Handler
	storage   port.FileStorage
	installer port.Installer
	patcher   port.Patcher
}

// NewHandler creates a DownloadComponents command handler.
func NewHandler(getPlan *getplan.Handler, storage port.FileStorage, installer port.Installer, patcher port.Patcher) *Handler {
	return &Handler{getPlan: getPlan, storage: storage, installer: installer, patcher: patcher}
}

// Handle downloads all selected components and returns per-component results.
// It runs the explicit three-phase pipeline of the plan: build an immutable
// plan (resolve releases, select artifacts), download every artifact
// concurrently, then install and patch each archive serially in the exact plan
// order.
//
// Downloads can run concurrently because they only write to per-source archive
// files; install mappings and config patches are applied serially, in the
// component order given in the command. This ordering keeps the assembled
// dist/ tree deterministic: concurrent install/patch would let a faster
// download clobber a config file a slower one already patched (e.g. ReGameDLL
// installs cstrike/game_init.cfg while ReGameDLL Bots patches bot_enable into
// the same file), making repeat runs non-idempotent. Failures are tracked per
// archive so a partial run still yields useful per-component status.
func (h *Handler) Handle(ctx context.Context, cmd Command) ([]Result, error) {
	plan, err := h.getPlan.Handle(ctx, getplan.Query{Components: cmd.Components, TargetOS: cmd.TargetOS})
	if err != nil {
		slog.Warn("download command received no components")
		return nil, err
	}

	results := planToResults(plan)

	// Phase 1: download every artifact concurrently.
	g, ctx := errgroup.WithContext(ctx)
	for i := range results {
		idx := i
		g.Go(func() error {
			for j := range results[idx].Archives {
				ar := &results[idx].Archives[j]
				if ar.Err != nil {
					continue
				}
				if err := h.downloadArtifact(ctx, results[idx].Component, ar, cmd.Reporter); err != nil {
					slog.Error("download failed", "component", results[idx].Component.ID, "source", ar.Source.Label(), "asset", ar.Artifact.Name, "error", err)
					ar.Err = err
					results[idx].Err = err
				}
			}
			slog.Info("component download complete", "component", results[idx].Component.ID, "archives", len(results[idx].Archives), "err", results[idx].Err)
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return results, err
	}

	// Phase 2: install and patch each downloaded archive serially, in the order
	// the components were passed. Downloads only write to per-source archive
	// files, but install/patch both mutate the shared dist/ tree, so running
	// this phase concurrently is not idempotent.
	for i := range results {
		for j := range results[i].Archives {
			ar := &results[i].Archives[j]
			if ar.Err != nil {
				continue
			}
			sourceID := entity.SourceKeyFor(results[i].Component.ID, ar.Source)
			if err := h.postInstall(ctx, results[i].Component, ar, sourceID, cmd); err != nil {
				ar.Err = err
				results[i].Err = err
				continue
			}
			if !cmd.PreserveArchives {
				if err := os.Remove(ar.SavedPath); err != nil && !os.IsNotExist(err) {
					slog.Error("failed to remove downloaded archive", "component", results[i].Component.ID, "source", sourceID, "path", ar.SavedPath, "error", err)
					ar.Err = fmt.Errorf("delete downloaded archive %s: %w", ar.SavedPath, err)
					results[i].Err = ar.Err
				}
			}
		}
	}

	slog.Info("download run finished", "completed", len(results))
	return results, nil
}

// planToResults translates a resolved plan into per-component result slots,
// preserving the plan order. Resolution failures become archive results with
// their error so partial runs report per-source status.
func planToResults(plan entity.DownloadPlan) []Result {
	results := make([]Result, len(plan.Components))
	for i, cp := range plan.Components {
		results[i].Component = cp.Component
		if cp.Err != nil {
			results[i].Err = cp.Err
			continue
		}
		for _, art := range cp.Artifacts {
			results[i].Archives = append(results[i].Archives, ArchiveResult{Source: art.Source, Artifact: art})
		}
		for _, f := range cp.Failures {
			results[i].Archives = append(results[i].Archives, ArchiveResult{Source: f.Source, Err: f.Err})
			results[i].Err = f.Err
		}
	}
	return results
}

// downloadArtifact downloads one planned artifact into the component's staging
// directory and stores the saved path on the archive result.
func (h *Handler) downloadArtifact(ctx context.Context, component entity.Component, ar *ArchiveResult, reporter port.ProgressReporter) error {
	sourceID := entity.SourceKeyFor(component.ID, ar.Source)
	slog.Info("downloading artifact",
		"component", component.ID,
		"source", sourceID,
		"tag", ar.Artifact.Version,
		"asset", ar.Artifact.Name,
	)

	asset := entity.Asset{
		Name:               ar.Artifact.Name,
		Size:               ar.Artifact.Size,
		BrowserDownloadURL: ar.Artifact.URL,
	}
	savedPath, err := h.storage.DownloadAsset(ctx, component, asset, sourceID, reporter)
	if err != nil {
		return err
	}
	ar.SavedPath = savedPath
	return nil
}

// postInstall applies install mappings and config patches for a downloaded
// archive and reports the progress states along the way.
func (h *Handler) postInstall(ctx context.Context, component entity.Component, ar *ArchiveResult, sourceID string, cmd Command) error {
	// After download, attempt to apply install mappings and config patches.
	// TargetDir is the directory where files are installed. By default the
	// tool assembles the final output inside <download_path>/dist/. An
	// OS-specific source installs with its own OS; a run without a target OS
	// (the "download everything" mode) installs every OS the component
	// declares so single archives that bundle both platforms land all their
	// builds (e.g. ReGameDLL's bin/linux32 and bin/win32) in dist/.
	installPath := component.DownloadPath
	if installPath == "" {
		installPath = filepath.Dir(ar.SavedPath)
	}
	if filepath.Base(installPath) != "dist" {
		installPath = filepath.Join(installPath, "dist")
	}

	installOSes := []entity.OS{ar.Artifact.OS}
	if installOSes[0] == "" {
		installOSes = component.SupportedOS
		if len(installOSes) == 0 {
			installOSes = []entity.OS{entity.OSLinux}
		}
	}

	if cmd.Reporter != nil {
		cmd.Reporter(sourceID, ar.Artifact.Size, ar.Artifact.Size, "Downloaded")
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
				cmd.Reporter(sourceID, ar.Artifact.Size, ar.Artifact.Size, "Installing...")
			}
			if err := h.installer.ApplyInstallMappings(ctx, bc, component, ar.SavedPath); err != nil {
				slog.Error("installer failed", "component", component.ID, "source", sourceID, "target_os", targetOS, "error", err)
				if cmd.Reporter != nil {
					cmd.Reporter(sourceID, ar.Artifact.Size, ar.Artifact.Size, "Install failed")
				}
				return err
			}
			if cmd.Reporter != nil {
				cmd.Reporter(sourceID, ar.Artifact.Size, ar.Artifact.Size, "Installed")
			}
		}
		if h.patcher != nil {
			if cmd.Reporter != nil {
				cmd.Reporter(sourceID, ar.Artifact.Size, ar.Artifact.Size, "Patching...")
			}
			if err := h.patcher.ApplyPatches(bc, component); err != nil {
				slog.Error("patcher failed", "component", component.ID, "source", sourceID, "target_os", targetOS, "error", err)
				if cmd.Reporter != nil {
					cmd.Reporter(sourceID, ar.Artifact.Size, ar.Artifact.Size, "Patch failed")
				}
				return err
			}
			if cmd.Reporter != nil {
				cmd.Reporter(sourceID, ar.Artifact.Size, ar.Artifact.Size, "Patched")
			}
		}
	}
	return nil
}
