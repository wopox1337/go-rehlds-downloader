package download

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
	"golang.org/x/sync/errgroup"
)

// Handler orchestrates component downloads against an explicit plan.
type Handler struct {
	getPlan      *getplan.Handler
	storage      port.FileStorage
	installer    port.Installer
	amxxCache    port.VerifiedAMXXCache
	forceRefresh bool
}

// NewHandler creates a DownloadComponents command handler.
func NewHandler(getPlan *getplan.Handler, storage port.FileStorage, installer port.Installer) *Handler {
	return &Handler{getPlan: getPlan, storage: storage, installer: installer}
}

// WithVerifiedAMXXCache equips this handler with a local verified release cache.
func (h *Handler) WithVerifiedAMXXCache(cache port.VerifiedAMXXCache, forceRefresh bool) *Handler {
	h.amxxCache, h.forceRefresh = cache, forceRefresh
	return h
}

// Handle downloads all selected components and returns per-component results.
// It runs the explicit three-phase pipeline of the plan: build an immutable
// plan (resolve the dependency graph when the command carries requirements,
// then resolve releases and select artifacts), download every artifact
// concurrently, then install and patch each archive serially in the exact plan
// order. A failed dependency resolution aborts the run before any download.
//
// Downloads can run concurrently because they only write to per-source archive
// files; install plans are applied serially, in the component order given in
// the command. This ordering keeps the assembled dist/ tree deterministic:
// concurrent install would let a faster download clobber a config file a
// slower one already patched (e.g. ReGameDLL installs cstrike/game_init.cfg
// while ReGameDLL Bots patches bot_enable into the same file), making repeat
// runs non-idempotent. Failures are tracked per archive so a partial run still
// yields useful per-component status.
func (h *Handler) Handle(ctx context.Context, cmd Command) ([]Result, error) {
	phaseStarted := time.Now()
	plan, err := h.getPlan.Handle(ctx, getplan.Query{Components: cmd.Components, Requirements: cmd.Requirements, TargetOS: cmd.TargetOS, TargetGame: cmd.TargetGame, ModularBase: cmd.ModularBase})
	if err != nil {
		port.Observe(ctx, "resolve_artifacts", time.Since(phaseStarted), 1, 1)
		slog.Warn("download plan build failed", "error", err)
		return nil, err
	}

	return h.HandlePlan(ctx, cmd, plan)
}

// HandlePlan installs the exact plan returned by Plan.Handle and confirmed by the user.
func (h *Handler) HandlePlan(ctx context.Context, cmd Command, plan entity.DownloadPlan) ([]Result, error) {
	phaseStarted := time.Now()
	results := planToResults(plan)
	if len(results) > 0 && results[0].Component.IsServerBase() {
		if results[0].Err != nil {
			return skipServerAddons(results), results[0].Err
		}
		if err := requireFreshServer(filepath.Join(effectiveOutputDir(cmd), "dist")); err != nil {
			return nil, err
		}
	}
	// Stale metadata never causes asset network traffic. Verify and stage
	// the entire local cohort before any downloads can touch the output.
	for i := range results {
		r := &results[i]
		if !isOfficialAMXXPlan(plan.Components[i]) || !hasLocalOnly(r) {
			continue
		}
		cleanup, err := h.restoreAMXX(ctx, r, cmd)
		if err != nil {
			failAMXX(r, fmt.Errorf("%w; no complete verified AMX Mod X bundle for %s: %w", r.Archives[0].Artifact.FallbackCause, r.Archives[0].Artifact.Version, err))
			continue
		}
		defer cleanup()
	}
	planned, unresolved := 0, 0
	for _, r := range results {
		if len(r.Archives) == 0 && r.Err != nil {
			planned++
			unresolved++
		}
		for _, archive := range r.Archives {
			planned++
			if archive.Err != nil {
				unresolved++
			}
		}
	}
	port.Observe(ctx, "resolve_artifacts", time.Since(phaseStarted), planned, unresolved)
	phaseStarted = time.Now()

	// Phase 1: download every artifact concurrently. The errgroup cancels the
	// derived context when Wait returns, so the install phase below must keep
	// using the original ctx.
	g, gctx := errgroup.WithContext(ctx)
	cleanups := make(chan func(), len(results))
	defer func() {
		close(cleanups)
		for cleanup := range cleanups {
			cleanup()
		}
	}()
	for i := range results {
		idx := i
		g.Go(func() error {
			r := &results[idx]
			official := isOfficialAMXXPlan(plan.Components[idx])
			if official && (r.Err != nil || hasLocalOnly(r)) {
				return nil
			}
			for j := range results[idx].Archives {
				ar := &results[idx].Archives[j]
				if ar.Err != nil {
					continue
				}
				if err := h.downloadArtifact(gctx, results[idx].Component, ar, cmd, cmd.Reporter); err != nil {
					slog.Error("download failed", "component", results[idx].Component.ID, "source", ar.Source.Label(), "asset", ar.Artifact.Name, "error", err)
					ar.Err = err
					results[idx].Err = err
				}
			}
			if official {
				if r.Err != nil {
					failure := r.Err
					if transientOnly(r) && !h.forceRefresh {
						cleanup, err := h.restoreAMXX(ctx, r, cmd)
						if err == nil {
							cleanups <- cleanup
							return nil
						}
						failure = fmt.Errorf("%w; no complete verified exact-tag AMX Mod X bundle: %w", failure, err)
					}
					failAMXX(r, failure)
				} else if h.amxxCache != nil {
					if err := h.amxxCache.Remember(ctx, r.artifacts(), r.archivePaths()); err != nil {
						slog.Debug("could not save verified AMX Mod X bundle", "error", err)
					}
				}
			}
			slog.Info("component download complete", "component", results[idx].Component.ID, "archives", len(results[idx].Archives), "err", results[idx].Err)
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return results, err
	}

	if len(results) > 0 && results[0].Component.IsServerBase() && results[0].Err != nil {
		return skipServerAddons(results), results[0].Err
	}

	downloaded := 0
	for _, r := range results {
		for _, archive := range r.Archives {
			if archive.Err == nil {
				downloaded++
			}
		}
	}
	port.Observe(ctx, "download_artifacts", time.Since(phaseStarted), planned-unresolved, planned-unresolved-downloaded)
	phaseStarted = time.Now()
	installAttempted, installFailed := 0, 0

	// Phase 2: install each downloaded archive serially, in the order the
	// components were passed. Downloads only write to per-source archive
	// files, but installs mutate the shared dist/ tree, so running this phase
	// concurrently is not idempotent.
	byID := make(map[string]*Result, len(results))
	for i := range results {
		byID[results[i].Component.ID] = &results[i]
	}
	for i := range results {
		if skipFailedDependencies(ctx, &results[i], plan.Components[i].Version, byID, cmd.Reporter) {
			continue
		}
		if results[i].Component.IsServerBase() {
			if err := h.installServerBase(ctx, &results[i], cmd); err != nil {
				results[i].Err = err
				for j := range results[i].Archives {
					ar := &results[i].Archives[j]
					if ar.Err == nil {
						ar.Err = fmt.Errorf("HLDS base was not installed: %w", err)
					}
					if cmd.Reporter != nil {
						cmd.Reporter(entity.SourceKeyFor(results[i].Component.ID, ar.Source), ar.Artifact.Size, ar.Artifact.Size, "Install failed")
					}
				}
				return skipServerAddons(results), err
			}
			installAttempted += len(results[i].Archives)
		}
		for j := range results[i].Archives {
			ar := &results[i].Archives[j]
			if ar.Err != nil {
				continue
			}
			sourceID := entity.SourceKeyFor(results[i].Component.ID, ar.Source)
			if !results[i].Component.IsServerBase() {
				installAttempted++
				if err := h.postInstall(ctx, results[i].Component, ar, sourceID, cmd); err != nil {
					installFailed++
					ar.Err = err
					results[i].Err = err
					continue
				}
			}
			if !cmd.PreserveArchives {
				if err := os.Remove(ar.SavedPath); err != nil && !os.IsNotExist(err) {
					installFailed++
					port.Observe(ctx, "cleanup_error", 0, 1, 1)
					slog.Error("failed to remove downloaded archive", "component", results[i].Component.ID, "source", sourceID, "path", ar.SavedPath, "error", err)
					ar.Err = fmt.Errorf("delete downloaded archive %s: %w", ar.SavedPath, err)
					results[i].Err = ar.Err
				}
			}
		}
	}

	port.Observe(ctx, "install_artifacts", time.Since(phaseStarted), installAttempted, installFailed)
	slog.Info("download run finished", "completed", len(results))
	return results, nil
}

// skipFailedDependencies keeps a downloaded add-on from patching the tree
// after one of its planned required components fails to install.
func skipFailedDependencies(ctx context.Context, result *Result, version string, byID map[string]*Result, report port.ProgressReporter) bool {
	for _, dep := range result.Component.DependenciesFor(version) {
		required := byID[dep.ID]
		if dep.Optional || required == nil || required.Err == nil {
			continue
		}
		err := fmt.Errorf("not installed because required component %s failed: %w", dep.ID, required.Err)
		result.Err = err
		for i := range result.Archives {
			archive := &result.Archives[i]
			if archive.Err == nil {
				archive.Err = err
			}
			if report != nil {
				report(archive.Artifact.SourceID(result.Component.ID), archive.Artifact.Size, archive.Artifact.Size, "Install failed")
			}
		}
		port.Observe(ctx, "install_dependency_error", 0, 1, 1)
		return true
	}
	return false
}

// skipServerAddons makes a failed base visible in summaries rather than
// mistakenly reporting downloaded (but never installed) add-ons as successes.
func skipServerAddons(results []Result) []Result {
	for i := 1; i < len(results); i++ {
		err := fmt.Errorf("not installed because the requested HLDS base failed")
		if results[i].Err == nil {
			results[i].Err = err
		}
		for j := range results[i].Archives {
			if results[i].Archives[j].Err == nil {
				results[i].Archives[j].Err = err
			}
		}
	}
	return results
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

// effectiveOutputDir returns the runtime-owned staging root for a command:
// an explicit OutputDir wins, otherwise the default staging root.
func effectiveOutputDir(cmd Command) string {
	if cmd.OutputDir != "" {
		return cmd.OutputDir
	}
	return DefaultOutputDir
}

// downloadArtifact downloads one planned artifact into the command's staging
// directory and stores the saved path on the archive result.
func (h *Handler) downloadArtifact(ctx context.Context, component entity.Component, ar *ArchiveResult, cmd Command, reporter port.ProgressReporter) error {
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
		Digest:             ar.Artifact.Digest,
		BrowserDownloadURL: ar.Artifact.URL,
	}
	savedPath, err := h.storage.DownloadAsset(ctx, effectiveOutputDir(cmd), component.ID, asset, sourceID, reporter)
	if err != nil {
		return err
	}
	ar.SavedPath = savedPath
	return nil
}

// postInstall applies the component's install plan for a downloaded archive
// and reports the progress states along the way. The install destination is
// the command's output directory: files are materialized under its dist/
// subdirectory, which is runtime configuration, not component metadata. An
// OS-specific source installs with its own OS; a run without a target OS (the
// "download everything" mode) installs every OS the component declares so
// single archives that bundle both platforms land all their builds (e.g.
// ReGameDLL's bin/linux32 and bin/win32) in dist/.
func (h *Handler) postInstall(ctx context.Context, component entity.Component, ar *ArchiveResult, sourceID string, cmd Command) error {
	installPath := filepath.Join(effectiveOutputDir(cmd), "dist")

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
			TargetDir: installPath,
			TargetOS:  targetOS,
		}
		switch {
		case cmd.TargetGame.ID != "":
			// A first-class game target defines the install directory of the
			// whole run (e.g. "valve" for Half-Life).
			bc.TargetGame = cmd.TargetGame.ID
			bc.GameDir = cmd.TargetGame.GameDir()
		case len(component.Games) > 0:
			// Legacy fallback: the component declares the game directory it
			// installs into when no explicit game target is given.
			bc.TargetGame = component.Games[0]
			bc.GameDir = component.Games[0]
		}

		if cmd.Reporter != nil {
			cmd.Reporter(sourceID, ar.Artifact.Size, ar.Artifact.Size, "Installing...")
		}
		ictx := entity.InstallContext{Build: bc, ArchivePath: ar.SavedPath}
		if err := h.installer.Install(ctx, component.InstallPlan, ictx); err != nil {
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
	return nil
}
