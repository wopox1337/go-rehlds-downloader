package stock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

type fakeRelease struct {
	release entity.Release
	err     error
	calls   int
}

func (f *fakeRelease) GetLatestRelease(context.Context, entity.Component, entity.ComponentSource) (entity.Release, error) {
	return entity.Release{}, errors.New("latest must not be used")
}
func (f *fakeRelease) GetReleaseByTag(_ context.Context, _ entity.Component, source entity.ComponentSource, tag string) (entity.Release, error) {
	f.calls++
	if source.URL != repository || tag != "public" {
		return entity.Release{}, fmt.Errorf("unexpected source %s / %s", source.URL, tag)
	}
	return f.release, f.err
}

type fakeStorage struct {
	err   error
	calls int
}

func (f *fakeStorage) DownloadAsset(_ context.Context, dir, _ string, a entity.Asset, _ string, _ port.ProgressReporter) (string, error) {
	f.calls++
	if f.err != nil {
		return "", f.err
	}
	return filepath.Join(dir, a.Name), nil
}

type fakeInstaller struct {
	err  error
	omit bool
}

func (f fakeInstaller) Install(_ context.Context, plan entity.InstallPlan, spec entity.InstallContext) error {
	if f.err != nil {
		return f.err
	}
	if len(plan) != 1 || plan[0].From != "**" || plan[0].To != "./" {
		return errors.New("not a full tree extract")
	}
	root := spec.Build.TargetDir
	if err := os.MkdirAll(filepath.Join(root, "cstrike"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, "cstrike", "liblist.gam"), []byte("game"), 0o644); err != nil {
		return err
	}
	if f.omit {
		return nil
	}
	return os.WriteFile(filepath.Join(root, "hlds_linux"), []byte("launcher"), 0o755)
}

func fullRelease() entity.Release {
	name := "goldsrc-hlds-cstrike-linux-x86.tar.xz"
	return entity.Release{TagName: "public", Assets: []entity.Asset{{Name: name, Size: 20, Digest: "sha256:" + strings.Repeat("a", 64), BrowserDownloadURL: repository + "/releases/download/public/" + name}}}
}

func TestSelectArchiveMatrix(t *testing.T) {
	for _, g := range []string{"valve", "cstrike", "dod", "tfc", "dmc", "ricochet", "gearbox", "czero"} {
		for _, branch := range []string{"public", "steam_legacy"} {
			for _, platform := range []string{"linux", "win32", "windows"} {
				os, wantLauncher, suffix := platform, "hlds_linux", ""
				if platform != "linux" {
					os, wantLauncher = "windows", "hlds.exe"
				}
				if branch == "steam_legacy" {
					suffix = "-steam_legacy"
				}
				name, launcher, err := selectArchive(Command{Game: g, Platform: platform, Branch: branch})
				want := "goldsrc-hlds-" + g + "-" + os + "-x86" + suffix + ".tar.xz"
				if err != nil || name != want || launcher != wantLauncher {
					t.Fatalf("%v: got %q %q %v, want %q %q", g, name, launcher, err, want, wantLauncher)
				}
			}
		}
	}
	for _, request := range []Command{{Game: "../valve", Platform: "linux", Branch: "public"}, {Game: "valve", Platform: "darwin", Branch: "public"}, {Game: "valve", Platform: "windows", Branch: "latest"}} {
		if _, _, err := selectArchive(request); !errors.Is(err, ErrInvalidTarget) {
			t.Fatalf("invalid request accepted: %v", request)
		}
	}
}

func TestHandlerPromotesOnlyVerifiedTree(t *testing.T) {
	out := t.TempDir()
	req := Command{Game: "cstrike", Platform: "linux", Branch: "public", Output: out}
	releases, storage := &fakeRelease{release: fullRelease()}, &fakeStorage{}
	h := NewHandler(releases, storage, fakeInstaller{})
	result, err := h.Handle(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if result.Directory != filepath.Join(out, "dist") || !strings.HasSuffix(result.Asset.Name, ".tar.xz") {
		t.Fatalf("wrong result: %#v", result)
	}
	if result, err := os.ReadFile(filepath.Join(out, "dist", "hlds_linux")); err != nil || string(result) != "launcher" {
		t.Fatalf("bad launcher %q: %v", result, err)
	}
	if _, err := h.Handle(context.Background(), req); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("existing install not refused: %v", err)
	}
	if releases.calls != 1 || storage.calls != 1 {
		t.Fatal("existing tree should be refused before a network lookup")
	}
	if entries, err := os.ReadDir(out); err != nil || len(entries) != 1 {
		t.Fatalf("staging files left behind: %v %v", entries, err)
	}
}

func TestHandlerFailuresNeverCreateDist(t *testing.T) {
	for _, what := range []string{"unpublished", "wrong tag", "no digest", "wrong URL", "download", "extract", "missing launcher"} {
		t.Run(what, func(t *testing.T) {
			r, s, i := fullRelease(), &fakeStorage{}, fakeInstaller{}
			switch what {
			case "unpublished":
				r.Assets = nil
			case "wrong tag":
				r.TagName = "steam_legacy"
			case "no digest":
				r.Assets[0].Digest = ""
			case "wrong URL":
				r.Assets[0].BrowserDownloadURL = "https://example.test/asset"
			case "download":
				s.err = errors.New("integrity check failed")
			case "extract":
				i.err = errors.New("archive cannot be read")
			case "missing launcher":
				i.omit = true
			}
			out := t.TempDir()
			_, err := NewHandler(&fakeRelease{release: r}, s, i).Handle(context.Background(), Command{Game: "cstrike", Platform: "linux", Branch: "public", Output: out})
			if err == nil {
				t.Fatal("expected install error")
			}
			entries, err := os.ReadDir(out)
			if err != nil || len(entries) != 0 {
				t.Fatalf("failed install left files: %v %v", entries, err)
			}
		})
	}
}
