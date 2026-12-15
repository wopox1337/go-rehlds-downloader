package stock

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

const repository = "https://github.com/hlds-run/goldsrc-builds"

// ErrInvalidTarget identifies unsupported game, platform or Steam branch input.
var ErrInvalidTarget = errors.New("invalid stock build target")

// Command selects exactly one clean GoldSrc server build.
type Command struct {
	Game, Platform, Branch, Output string
	Progress                       port.ProgressReporter
}

// Result identifies the verified archive and the installed server directory.
type Result struct {
	Directory string
	Asset     entity.Asset
}

// Handler installs stock archives without modifying an existing server tree.
type Handler struct {
	releases  port.ReleaseRepository
	storage   port.FileStorage
	installer port.Installer
}

func NewHandler(releases port.ReleaseRepository, storage port.FileStorage, installer port.Installer) *Handler {
	return &Handler{releases, storage, installer}
}

func (h *Handler) Handle(ctx context.Context, cmd Command) (Result, error) {
	name, launcher, err := selectArchive(cmd)
	if err != nil {
		return Result{}, err
	}
	output := cmd.Output
	if output == "" {
		output = strings.TrimSuffix(name, ".tar.xz")
	}
	output, err = filepath.Abs(output)
	if err != nil {
		return Result{}, err
	}
	destination := filepath.Join(output, "dist")
	if err := requireAbsent(destination); err != nil {
		return Result{}, err
	}
	asset, err := h.resolve(ctx, name, cmd.Branch)
	if err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(output, 0o755); err != nil {
		return Result{}, fmt.Errorf("create output directory: %w", err)
	}
	scratch, err := os.MkdirTemp(output, ".goldsrc-*")
	if err != nil {
		return Result{}, fmt.Errorf("create staging directory: %w", err)
	}
	defer os.RemoveAll(scratch)
	archive, err := h.storage.DownloadAsset(ctx, scratch, "stock", asset, "stock", cmd.Progress)
	if err != nil {
		return Result{}, fmt.Errorf("download verified stock archive: %w", err)
	}
	tree := filepath.Join(scratch, "dist")
	plan := entity.InstallPlan{{Kind: entity.OpExtract, From: "**", To: "./"}}
	if err := h.installer.Install(ctx, plan, entity.InstallContext{
		ArchivePath: archive, Build: entity.BuildContext{TargetDir: tree},
	}); err != nil {
		return Result{}, fmt.Errorf("extract stock archive: %w", err)
	}
	for _, required := range []string{launcher, filepath.Join(cmd.Game, "liblist.gam")} {
		fi, err := os.Stat(filepath.Join(tree, required))
		if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
			return Result{}, fmt.Errorf("stock archive is missing required file %s", required)
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := requireAbsent(destination); err != nil {
		return Result{}, err
	}
	if err := os.Rename(tree, destination); err != nil {
		return Result{}, fmt.Errorf("promote verified stock server: %w", err)
	}
	return Result{Directory: destination, Asset: asset}, nil
}

func requireAbsent(destination string) error {
	if _, err := os.Lstat(destination); err == nil {
		return fmt.Errorf("%s already exists; choose a fresh --output directory", destination)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect target directory: %w", err)
	}
	return nil
}

func (h *Handler) resolve(ctx context.Context, name, tag string) (entity.Asset, error) {
	release, err := h.releases.GetReleaseByTag(ctx, entity.Component{ID: "stock", Name: "GoldSrc stock servers"}, entity.ComponentSource{URL: repository}, tag)
	if err != nil {
		return entity.Asset{}, fmt.Errorf("resolve GoldSrc release %s: %w", tag, err)
	}
	if release.TagName != tag {
		return entity.Asset{}, fmt.Errorf("unexpected GoldSrc tag %q; wanted %q", release.TagName, tag)
	}
	asset, ok := release.SelectAsset(name)
	if !ok {
		return entity.Asset{}, fmt.Errorf("stock archive %s is not published in the %s release: %w", name, tag, entity.ErrNoBinaryAsset)
	}
	digest, ok := strings.CutPrefix(asset.Digest, "sha256:")
	bytes, err := hex.DecodeString(digest)
	if asset.Size <= 0 || asset.Size > 2<<30 || !ok || err != nil || len(bytes) != 32 ||
		asset.BrowserDownloadURL != repository+"/releases/download/"+tag+"/"+name {
		return entity.Asset{}, fmt.Errorf("stock archive %s lacks valid release metadata or a SHA-256 digest", name)
	}
	return asset, nil
}

func legacySuffix(branch string) string {
	if branch == "steam_legacy" {
		return "-steam_legacy"
	}
	return ""
}

func selectArchive(cmd Command) (name, launcher string, err error) {
	switch cmd.Game {
	case "valve", "cstrike", "dod", "tfc", "dmc", "ricochet", "gearbox", "czero":
	default:
		return "", "", fmt.Errorf("%w: --game must be valve, cstrike, dod, tfc, dmc, ricochet, gearbox or czero", ErrInvalidTarget)
	}
	osName := cmd.Platform
	switch osName {
	case "linux":
		launcher = "hlds_linux"
	case "win32", "windows":
		osName, launcher = "windows", "hlds.exe"
	default:
		return "", "", fmt.Errorf("%w: --os must be linux or windows", ErrInvalidTarget)
	}
	switch cmd.Branch {
	case "public", "steam_legacy":
	default:
		return "", "", fmt.Errorf("%w: --branch must be public or steam_legacy", ErrInvalidTarget)
	}
	return fmt.Sprintf("goldsrc-hlds-%s-%s-x86%s.tar.xz", cmd.Game, osName, legacySuffix(cmd.Branch)), launcher, nil
}
