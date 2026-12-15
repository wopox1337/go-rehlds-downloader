package download

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
)

type baseTestInstaller struct {
	broken bool
	calls  []string
}

func (i *baseTestInstaller) Install(_ context.Context, _ entity.InstallPlan, ictx entity.InstallContext) error {
	dir := ictx.Build.TargetDir
	if filepath.Base(filepath.Dir(dir)) == "dist" || !strings.HasPrefix(filepath.Base(filepath.Dir(dir)), ".goldsrc-") {
		i.calls = append(i.calls, "addon")
		if _, err := os.Stat(filepath.Join(dir, "hlds_linux")); err != nil {
			return errors.New("base not promoted before addon")
		}
		return nil
	}
	i.calls = append(i.calls, "base")
	if err := os.MkdirAll(filepath.Join(dir, "cstrike"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "hlds_linux"), []byte("launcher"), 0o755); err != nil {
		return err
	}
	if !i.broken {
		return os.WriteFile(filepath.Join(dir, "cstrike", "liblist.gam"), []byte("metadata"), 0o644)
	}
	return nil
}

func TestServerBaseInstallsBeforeAddonsOrStops(t *testing.T) {
	const repoURL = "https://github.com/hlds-run/goldsrc-builds"
	const name = "goldsrc-hlds-cstrike-linux-x86.tar.xz"
	base := entity.Component{ID: "hlds", Kind: entity.ComponentServerBase,
		Versions: entity.ComponentVersions{{Version: "public", Tag: "public"}},
		Sources:  []entity.ComponentSource{{URL: repoURL, OS: entity.OSLinux}}}
	addon := entity.Component{ID: "addon", Sources: []entity.ComponentSource{{URL: "https://example.test/addon", AssetPattern: "addon.zip"}}}
	rel := entity.Release{TagName: "public", Assets: []entity.Asset{
		{Name: name, Size: 123, BrowserDownloadURL: repoURL + "/releases/download/public/" + name, Digest: "sha256:" + strings.Repeat("a", 64)},
		{Name: "addon.zip", Size: 123, BrowserDownloadURL: "https://example.test/addon.zip"}}}
	for _, tc := range []struct {
		name             string
		broken, existing bool
		want             string
	}{{"valid", false, false, "base,addon"}, {"invalid", true, false, "base"}, {"existing", false, true, ""}} {
		t.Run(tc.name, func(t *testing.T) {
			out := t.TempDir()
			if tc.existing {
				if err := os.Mkdir(filepath.Join(out, "dist"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			installer := &baseTestInstaller{broken: tc.broken}
			h := NewHandler(getplan.NewHandler(getrelease.NewHandler(&fakeReleaseRepo{release: rel}), nil), &fakeStorage{savedPath: filepath.Join(out, "fixture")}, installer)
			cmd := Command{Components: []entity.Component{addon, base}, TargetGame: entity.Game{ID: "cstrike"}, TargetOS: entity.OSLinux, OutputDir: out, PreserveArchives: true}
			results, err := h.Handle(context.Background(), cmd)
			if (err != nil) != (tc.broken || tc.existing) || strings.Join(installer.calls, ",") != tc.want {
				t.Fatalf("calls=%v err=%v", installer.calls, err)
			}
			if tc.broken {
				if _, err := os.Stat(filepath.Join(out, "dist")); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("partial dist exists: %v", err)
				}
				if results[1].Err == nil || results[1].Archives[0].Err == nil {
					t.Fatal("skipped add-on reported as installed")
				}
			}
		})
	}
}
