package download

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// installServerBase verifies the extracted tree before publishing dist.
func (h *Handler) installServerBase(ctx context.Context, result *Result, cmd Command) error {
	destination := filepath.Join(effectiveOutputDir(cmd), "dist")
	if err := requireFreshServer(destination); err != nil {
		return err
	}
	scratch, err := os.MkdirTemp(filepath.Dir(destination), ".goldsrc-*")
	if err != nil {
		return fmt.Errorf("create HLDS staging directory: %w", err)
	}
	defer os.RemoveAll(scratch)
	staged := filepath.Join(scratch, "dist")
	if len(result.Archives) == 0 {
		return fmt.Errorf("no archives resolved for the HLDS base")
	}
	for i := range result.Archives {
		ar := &result.Archives[i]
		sourceID := entity.SourceKeyFor(result.Component.ID, ar.Source)
		if cmd.Reporter != nil {
			cmd.Reporter(sourceID, ar.Artifact.Size, ar.Artifact.Size, "Installing...")
		}
		install := entity.InstallContext{Build: entity.BuildContext{
			TargetDir: staged, TargetOS: cmd.TargetOS, TargetGame: cmd.TargetGame.ID, GameDir: cmd.TargetGame.GameDir(),
		}, ArchivePath: ar.SavedPath}
		if err := h.installer.Install(ctx, result.Component.InstallPlan, install); err != nil {
			ar.Err = err
			return fmt.Errorf("install HLDS archive %s: %w", ar.Artifact.Name, err)
		}
	}
	launcher := "hlds_linux"
	if cmd.TargetOS == entity.OSWin32 {
		launcher = "hlds.exe"
	}
	for _, required := range []string{launcher, filepath.Join(cmd.TargetGame.GameDir(), "liblist.gam")} {
		fi, err := os.Stat(filepath.Join(staged, required))
		if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
			return fmt.Errorf("HLDS archive is missing required file %s", required)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := requireFreshServer(destination); err != nil {
		return err
	}
	if err := os.Rename(staged, destination); err != nil {
		return fmt.Errorf("promote verified HLDS server: %w", err)
	}
	if cmd.Reporter != nil {
		for _, ar := range result.Archives {
			cmd.Reporter(entity.SourceKeyFor(result.Component.ID, ar.Source), ar.Artifact.Size, ar.Artifact.Size, "Installed")
		}
	}
	return nil
}

func requireFreshServer(destination string) error {
	if _, err := os.Lstat(destination); err == nil {
		return fmt.Errorf("%s already exists; choose a fresh --output directory for the HLDS base", destination)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect target directory: %w", err)
	}
	return nil
}
