package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/config"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/filesystem"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/resolve"
)

type amxxCLIRepo struct {
	release entity.Release
	err     error
}

func (r *amxxCLIRepo) GetLatestRelease(context.Context, entity.Component, entity.ComponentSource) (entity.Release, error) {
	return r.release, r.err
}
func (*amxxCLIRepo) GetReleaseByTag(context.Context, entity.Component, entity.ComponentSource, string) (entity.Release, error) {
	return entity.Release{}, errors.New("unexpected pinned lookup")
}

type amxxCLIStore struct {
	err       error
	downloads int
	only      string
}

func (s *amxxCLIStore) DownloadAsset(_ context.Context, dir, id string, a entity.Asset, _ string, _ port.ProgressReporter) (string, error) {
	s.downloads++
	if s.err != nil && (s.only == "" || strings.Contains(a.Name, s.only)) {
		return "", s.err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, a.Name)
	return path, os.WriteFile(path, []byte(a.Name), 0o600)
}

type amxxCLIInstaller struct{ installs int }

func (i *amxxCLIInstaller) Install(_ context.Context, _ entity.InstallPlan, c entity.InstallContext) error {
	if _, err := os.ReadFile(c.ArchivePath); err != nil {
		return err
	}
	i.installs++
	return nil
}

func TestAMXXCLIWholeBundleFallbackAndRefresh(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", root)
	t.Setenv("LOCALAPPDATA", root)
	t.Setenv("HOME", root)
	ctx := context.Background()
	catalog, err := config.LoadCatalogs(nil, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	r, err := entity.NewResolver(catalog.List())
	if err != nil {
		t.Fatal(err)
	}
	cache := filesystem.NewAMXXCache()
	build := func(tag string) entity.Release {
		result := entity.Release{TagName: tag}
		for _, osName := range []string{"linux.tar.gz", "windows.zip"} {
			for _, variant := range []string{"base", "cstrike"} {
				name := "amxmodx-1.10.0-git" + strings.TrimPrefix(tag, "1.10.0.") + "-" + variant + "-" + osName
				result.Assets = append(result.Assets, entity.Asset{Name: name, Size: int64(len(name)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(name))), BrowserDownloadURL: "https://github.com/alliedmodders/amxmodx/releases/download/" + tag + "/" + name})
			}
		}
		return result
	}
	api := &amxxCLIRepo{release: build("1.10.0.5491")}
	storage := &amxxCLIStore{}
	installer := &amxxCLIInstaller{}
	exec := func(label, platform string, refresh, preserve bool) (string, error) {
		t.Helper()
		get := getrelease.NewHandler(api)
		plan := getplan.NewHandler(get, r).WithVerifiedAMXXCache(cache, refresh)
		a := &app.Application{Catalog: listcomponents.NewHandler(catalog), GetRelease: get, Plan: plan, Resolve: resolve.NewHandler(r), Download: download.NewHandler(plan, storage, installer).WithVerifiedAMXXCache(cache, refresh)}
		cmd := NewRootCommand(func(cmd *cobra.Command, _ []string) int { return Run(ctx, a, cmd) })
		args := []string{"--component", "amxmodx", "--game", "cstrike", "--output", filepath.Join(root, label)}
		if platform != "" {
			args = append(args, "--os", platform)
		}
		if refresh {
			args = append(args, "--refresh")
		}
		if preserve {
			args = append(args, "--preserve-archives")
		}
		cmd.SetArgs(args)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		err := cmd.ExecuteContext(ctx)
		return out.String(), err
	}

	api.err = entity.ErrGitHubRateLimited
	if out, err := exec("missing", "linux", false, false); err == nil || !strings.Contains(out, "no complete verified local AMX Mod X bundle") {
		t.Fatalf("missing cache accepted: %s %v", out, err)
	}
	api.err = nil
	for _, platform := range []string{"linux", "win32", ""} {
		if out, err := exec("seed-"+platform, platform, false, false); err != nil || !strings.Contains(out, "1.10.0.5491") {
			t.Fatalf("seed failed: %s %v", out, err)
		}
	}
	api.err = entity.ErrGitHubRateLimited
	storage.err = errors.New("must not fetch stale archives")
	dlBefore, insBefore := storage.downloads, installer.installs
	for _, platform := range []string{"linux", "win32", ""} {
		if out, err := exec("fallback-"+platform, platform, false, true); err != nil || !strings.Contains(out, "1.10.0.5491 (verified local cache)") {
			t.Fatalf("fallback failed: %s %v", out, err)
		}
		matches, _ := filepath.Glob(filepath.Join(root, "fallback-"+platform, "amxmodx-*"))
		want := 2
		if platform == "" {
			want = 4
		}
		if len(matches) != want {
			t.Fatalf("preserve archives: got %d, want %d", len(matches), want)
		}
	}
	if storage.downloads != dlBefore || installer.installs-insBefore != 8 {
		t.Fatalf("stale fallback used network or partial installation")
	}
	if out, err := exec("refresh", "win32", true, false); err == nil || !strings.Contains(out, "rate limited") || strings.Contains(out, "verified local cache") {
		t.Fatalf("refresh used stale cache: %s %v", out, err)
	}
	api.err = nil
	storage.err = entity.ErrAssetTransient
	if out, err := exec("cdn", "linux", false, false); err != nil || !strings.Contains(out, "1.10.0.5491 (verified local cache)") {
		t.Fatalf("exact-tag CDN fallback failed: %s %v", out, err)
	}
	api.release = build("1.10.0.5492")
	storage.only = "-cstrike-"
	insBefore = installer.installs
	if out, err := exec("cdn-new", "linux", false, false); err == nil || strings.Contains(out, "1.10.0.5491") || !strings.Contains(out, "exact-tag") {
		t.Fatalf("CDN fallback changed planned tag: %s %v", out, err)
	}
	if installer.installs != insBefore {
		t.Fatal("new Base was installed despite failed Counter-Strike archive")
	}
	storage.only = ""
	api.err = entity.ErrGitHubTransient
	if out, err := exec("old-after-preview", "linux", false, false); err != nil || !strings.Contains(out, "1.10.0.5491 (verified local cache)") {
		t.Fatalf("metadata-only newer build erased verified bundle: %s %v", out, err)
	}
	api.err = nil
	api.release = build("1.10.0.5491")
	storage.err = errors.New("release asset is missing (HTTP 404)")
	if out, err := exec("cdn-404", "linux", false, false); err == nil || !strings.Contains(out, "HTTP 404") || strings.Contains(out, "verified local cache") {
		t.Fatalf("missing CDN asset used fallback: %s %v", out, err)
	}
	storage.err = errors.New("SHA-256 mismatch")
	if out, err := exec("cdn-sha", "linux", false, false); err == nil || !strings.Contains(out, "SHA-256 mismatch") || strings.Contains(out, "verified local cache") {
		t.Fatalf("integrity failure used fallback: %s %v", out, err)
	}
}
