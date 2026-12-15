package download

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// installServerBase verifies the extracted tree before publishing dist.
func (h *Handler) installServerBase(ctx context.Context, plan entity.InstallPlan, install entity.InstallContext) error {
	destination := install.Build.TargetDir
	if err := requireFreshServer(destination); err != nil {
		return err
	}
	scratch, err := os.MkdirTemp(filepath.Dir(destination), ".goldsrc-*")
	if err != nil {
		return fmt.Errorf("create HLDS staging directory: %w", err)
	}
	defer os.RemoveAll(scratch)
	install.Build.TargetDir = filepath.Join(scratch, "dist")
	if err := h.installer.Install(ctx, plan, install); err != nil {
		return err
	}
	launcher := "hlds_linux"
	if install.Build.TargetOS == entity.OSWin32 {
		launcher = "hlds.exe"
	}
	for _, required := range []string{launcher, filepath.Join(install.Build.TargetGame, "liblist.gam")} {
		fi, err := os.Stat(filepath.Join(install.Build.TargetDir, required))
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
	if err := os.Rename(install.Build.TargetDir, destination); err != nil {
		return fmt.Errorf("promote verified HLDS server: %w", err)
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
