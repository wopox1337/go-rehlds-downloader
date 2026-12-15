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

type modularInstaller struct {
	t      *testing.T
	stages []string
	bad    bool
}

func (m *modularInstaller) Install(_ context.Context, _ entity.InstallPlan, ictx entity.InstallContext) error {
	layer := filepath.Base(ictx.ArchivePath)
	dir := ictx.Build.TargetDir
	m.stages = append(m.stages, layer)
	if !strings.HasPrefix(filepath.Base(filepath.Dir(dir)), ".goldsrc-") {
		m.t.Fatalf("layer %q installed outside staging directory (%s)", layer, dir)
	}
	for i, prior := range m.stages[:len(m.stages)-1] {
		if _, err := os.Stat(filepath.Join(dir, prior+".marker")); err != nil {
			m.t.Fatalf("prior layer %d %q not staged before %q: %v", i, prior, layer, err)
		}
	}
	if m.bad && layer == "dod" {
		return errors.New("bad layer")
	}
	if err := os.MkdirAll(filepath.Join(dir, "dod"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, layer+".marker"), []byte("layer"), 0o644); err != nil {
		return err
	}
	switch layer {
	case "engine":
		return os.WriteFile(filepath.Join(dir, "hlds_linux"), []byte("launcher"), 0o755)
	case "dod":
		return os.WriteFile(filepath.Join(dir, "dod", "liblist.gam"), []byte("metadata"), 0o644)
	}
	return nil
}

func TestInstallAllLayersAtomicallyInManifestOrder(t *testing.T) {
	for _, name := range []string{"success", "rollback"} {
		t.Run(name, func(t *testing.T) {
			out := t.TempDir()
			in := &modularInstaller{t: t, bad: name == "rollback"}
			h := NewHandler(nil, nil, in)
			result := Result{Component: entity.Component{ID: "hlds"}}
			for _, id := range []string{"runtime", "engine", "base", "dod"} {
				result.Archives = append(result.Archives, ArchiveResult{SavedPath: filepath.Join(out, id), Artifact: entity.Artifact{Name: id}})
			}
			err := h.installServerBase(context.Background(), &result, Command{TargetOS: entity.OSLinux, TargetGame: entity.Game{ID: "dod"}, OutputDir: out})
			if strings.Join(in.stages, ",") != "runtime,engine,base,dod" {
				t.Fatalf("stages=%v", in.stages)
			}
			if in.bad {
				if err == nil || !strings.Contains(err.Error(), "bad layer") || result.Archives[3].Err == nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if _, err := os.Stat(filepath.Join(out, "dist")); !os.IsNotExist(err) {
					t.Fatalf("partially published: %v", err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(filepath.Join(out, "dist", "dod", "liblist.gam")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
