package download

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
	getrelease "github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
)

// fakeReleaseRepo implements port.ReleaseRepository for tests.
type fakeReleaseRepo struct {
	release entity.Release
	err     error
}

func (f *fakeReleaseRepo) GetLatestRelease(ctx context.Context, component entity.Component, source entity.ComponentSource) (entity.Release, error) {
	return f.release, f.err
}

func (f *fakeReleaseRepo) GetReleaseByTag(_ context.Context, _ entity.Component, _ entity.ComponentSource, _ string) (entity.Release, error) {
	return f.release, f.err
}

// failingReleaseRepo fails release resolution for sources matching failURL.
type failingReleaseRepo struct {
	release entity.Release
	failURL string
}

func (f *failingReleaseRepo) GetLatestRelease(ctx context.Context, component entity.Component, source entity.ComponentSource) (entity.Release, error) {
	if source.URL == f.failURL {
		return entity.Release{}, errors.New("resolve failed")
	}
	return f.release, nil
}

func (f *failingReleaseRepo) GetReleaseByTag(ctx context.Context, component entity.Component, source entity.ComponentSource, _ string) (entity.Release, error) {
	return f.GetLatestRelease(ctx, component, source)
}

// fakeStorage implements port.FileStorage for tests.
type fakeStorage struct {
	mu        sync.Mutex
	savedPath string
	called    bool
	sourceID  string
	err       error
}

func (f *fakeStorage) DownloadAsset(ctx context.Context, dir, componentID string, asset entity.Asset, sourceID string, reporter port.ProgressReporter) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.called = true
	f.sourceID = sourceID
	if f.err != nil {
		return "", f.err
	}
	return f.savedPath, nil
}

// fakeInstaller records calls.
type fakeInstaller struct {
	called   bool
	calls    int
	bc       entity.BuildContext
	bcs      []entity.BuildContext
	archives []string
	err      error
}

func (f *fakeInstaller) Install(ctx context.Context, plan entity.InstallPlan, ictx entity.InstallContext) error {
	f.called = true
	f.calls++
	f.bc = ictx.Build
	f.bcs = append(f.bcs, ictx.Build)
	f.archives = append(f.archives, ictx.ArchivePath)
	return f.err
}

// cancelAwareInstaller fails the install if the context handed to it is
// already canceled. errgroup.WithContext cancels its derived context when
// Wait returns, so the install phase must keep using the original ctx.
type cancelAwareInstaller struct{}

func (cancelAwareInstaller) Install(ctx context.Context, _ entity.InstallPlan, _ entity.InstallContext) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("install context must stay live after downloads: %w", err)
	}
	return nil
}

func TestHandler_Handle_Success(t *testing.T) {
	rel := entity.Release{TagName: "v1.0.0", Assets: []entity.Asset{{Name: "comp-1.0.zip", Size: 123, BrowserDownloadURL: "http://example.com/comp-1.0.zip"}}}
	repo := &fakeReleaseRepo{release: rel}
	getRelHandler := getrelease.NewHandler(repo)
	storage := &fakeStorage{savedPath: "./tmp/comp-1.0.zip"}
	ins := &fakeInstaller{}

	h := NewHandler(getplan.NewHandler(getRelHandler, nil), storage, ins)

	comp := entity.Component{ID: "comp", Name: "Comp", Sources: []entity.ComponentSource{{URL: "https://example.com/comp"}}, Games: []string{"cstrike"}, SupportedOS: []entity.OS{"linux"}}
	cmd := Command{Components: []entity.Component{comp}}

	results, err := h.Handle(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	res := results[0]
	if len(res.Archives) != 1 {
		t.Fatalf("expected 1 archive result, got %d", len(res.Archives))
	}
	if res.Archives[0].SavedPath != storage.savedPath {
		t.Fatalf("saved path mismatch: want %s got %s", storage.savedPath, res.Archives[0].SavedPath)
	}
	if res.Err != nil {
		t.Fatalf("unexpected result error: %v", res.Err)
	}
	if !storage.called {
		t.Fatalf("storage was not called")
	}
	if !ins.called {
		t.Fatalf("installer was not called")
	}
}

func TestHandler_Handle_InstallPhaseUsesLiveContext(t *testing.T) {
	rel := entity.Release{TagName: "v1.0.0", Assets: []entity.Asset{{Name: "comp-1.0.zip", Size: 123, BrowserDownloadURL: "http://example.com/comp-1.0.zip"}}}
	h := NewHandler(
		getplan.NewHandler(getrelease.NewHandler(&fakeReleaseRepo{release: rel}), nil),
		&fakeStorage{savedPath: "./tmp/comp-1.0.zip"},
		cancelAwareInstaller{},
	)
	comp := entity.Component{ID: "comp", Name: "Comp", Sources: []entity.ComponentSource{{URL: "https://example.com/comp"}}, Games: []string{"cstrike"}, SupportedOS: []entity.OS{"linux"}}

	results, err := h.Handle(context.Background(), Command{Components: []entity.Component{comp}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("install must run with a live context, got %+v", results[0])
	}
}

func TestHandler_Handle_InstallerErrorRecorded(t *testing.T) {
	rel := entity.Release{TagName: "v1.0.0", Assets: []entity.Asset{{Name: "comp-1.0.zip", Size: 123, BrowserDownloadURL: "http://example.com/comp-1.0.zip"}}}
	repo := &fakeReleaseRepo{release: rel}
	getRelHandler := getrelease.NewHandler(repo)
	storage := &fakeStorage{savedPath: "./tmp/comp-1.0.zip"}
	ins := &fakeInstaller{err: errors.New("install failed")}

	h := NewHandler(getplan.NewHandler(getRelHandler, nil), storage, ins)

	comp := entity.Component{ID: "comp", Name: "Comp", Sources: []entity.ComponentSource{{URL: "https://example.com/comp"}}}
	cmd := Command{Components: []entity.Component{comp}}

	results, err := h.Handle(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	res := results[0]
	if res.Err == nil {
		t.Fatalf("expected installer error recorded in result.Err")
	}
	if len(res.Archives) != 1 || res.Archives[0].Err == nil {
		t.Fatalf("expected installer error recorded in archive result")
	}
	if res.Archives[0].Err.Error() != "install failed" {
		t.Fatalf("unexpected error message: %v", res.Archives[0].Err)
	}
}

func TestHandler_Handle_InstallsIntoDistSubdirectory(t *testing.T) {
	rel := entity.Release{TagName: "v1.0.0", Assets: []entity.Asset{{Name: "comp-1.0.zip", Size: 123, BrowserDownloadURL: "http://example.com/comp-1.0.zip"}}}
	repo := &fakeReleaseRepo{release: rel}
	getRelHandler := getrelease.NewHandler(repo)
	storage := &fakeStorage{savedPath: "./tmp/comp-1.0.zip"}
	ins := &fakeInstaller{}

	h := NewHandler(getplan.NewHandler(getRelHandler, nil), storage, ins)

	comp := entity.Component{ID: "comp", Name: "Comp", Sources: []entity.ComponentSource{{URL: "https://example.com/comp"}}, Games: []string{"cstrike"}, SupportedOS: []entity.OS{"linux"}}
	cmd := Command{Components: []entity.Component{comp}, OutputDir: "./out"}

	_, err := h.Handle(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ins.called {
		t.Fatalf("installer was not called")
	}
	if ins.bc.TargetDir != filepath.Clean("./out/dist") {
		t.Fatalf("expected install target %q, got %q", filepath.Clean("./out/dist"), ins.bc.TargetDir)
	}
}

func TestHandler_Handle_MultiSourceDownloadsEverySource(t *testing.T) {
	rel := entity.Release{TagName: "1.10.0", Assets: []entity.Asset{{Name: "amxmodx.zip", Size: 123, BrowserDownloadURL: "http://example.com/amxmodx.zip"}}}
	repo := &fakeReleaseRepo{release: rel}
	getRelHandler := getrelease.NewHandler(repo)
	storage := &fakeStorage{savedPath: "./tmp/amxmodx.zip"}
	ins := &fakeInstaller{}

	h := NewHandler(getplan.NewHandler(getRelHandler, nil), storage, ins)

	comp := entity.Component{
		ID:   "amxmodx",
		Name: "AMX Mod X",

		Sources: []entity.ComponentSource{
			{OS: entity.OSLinux, Variant: "base", URL: "https://example.com/base-linux"},
			{OS: entity.OSLinux, Variant: "cstrike", URL: "https://example.com/cstrike-linux"},
		},
	}
	cmd := Command{Components: []entity.Component{comp}, TargetOS: entity.OSLinux}

	results, err := h.Handle(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	res := results[0]
	if len(res.Archives) != 2 {
		t.Fatalf("expected 2 archive results, got %d", len(res.Archives))
	}
	if res.Archives[0].Source.Label() != "linux:base" || res.Archives[1].Source.Label() != "linux:cstrike" {
		t.Errorf("unexpected source order: %s, %s", res.Archives[0].Source.Label(), res.Archives[1].Source.Label())
	}
	if res.Archives[0].Err != nil || res.Archives[1].Err != nil {
		t.Errorf("unexpected archive errors: %v, %v", res.Archives[0].Err, res.Archives[1].Err)
	}
	if res.Err != nil {
		t.Errorf("unexpected result error: %v", res.Err)
	}
	if ins.calls != 2 {
		t.Errorf("installer calls = %d, want 2", ins.calls)
	}
}

// TestHandler_Handle_AllOSDownloadsEverySource verifies an empty TargetOS
// (the default) downloads every source of every OS and installs each archive
// with the source's own OS in the build context.
func TestHandler_Handle_AllOSDownloadsEverySource(t *testing.T) {
	rel := entity.Release{TagName: "1.10.0", Assets: []entity.Asset{{Name: "amxmodx.zip", Size: 123, BrowserDownloadURL: "http://example.com/amxmodx.zip"}}}
	repo := &fakeReleaseRepo{release: rel}
	getRelHandler := getrelease.NewHandler(repo)
	storage := &fakeStorage{savedPath: "./tmp/amxmodx.zip"}
	ins := &fakeInstaller{}

	h := NewHandler(getplan.NewHandler(getRelHandler, nil), storage, ins)

	comp := entity.Component{
		ID:   "amxmodx",
		Name: "AMX Mod X",

		Sources: []entity.ComponentSource{
			{OS: entity.OSLinux, Variant: "base", URL: "https://example.com/base-linux"},
			{OS: entity.OSLinux, Variant: "cstrike", URL: "https://example.com/cstrike-linux"},
			{OS: entity.OSWin32, Variant: "base", URL: "https://example.com/base-win32"},
			{OS: entity.OSWin32, Variant: "cstrike", URL: "https://example.com/cstrike-win32"},
		},
	}
	cmd := Command{Components: []entity.Component{comp}}

	results, err := h.Handle(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	res := results[0]
	if len(res.Archives) != 4 {
		t.Fatalf("expected 4 archive results for all-OS mode, got %d", len(res.Archives))
	}
	wantOrder := []string{"linux:base", "linux:cstrike", "win32:base", "win32:cstrike"}
	for i, want := range wantOrder {
		if got := res.Archives[i].Source.Label(); got != want {
			t.Errorf("archives[%d] source = %q, want %q", i, got, want)
		}
		if res.Archives[i].Err != nil {
			t.Errorf("archives[%d] error = %v", i, res.Archives[i].Err)
		}
	}
	if res.Err != nil {
		t.Errorf("unexpected result error: %v", res.Err)
	}
	if ins.calls != 4 {
		t.Errorf("installer calls = %d, want 4", ins.calls)
	}
	wantOS := []entity.OS{entity.OSLinux, entity.OSLinux, entity.OSWin32, entity.OSWin32}
	for i, want := range wantOS {
		if ins.bcs[i].TargetOS != want {
			t.Errorf("installer[%d] TargetOS = %q, want %q", i, ins.bcs[i].TargetOS, want)
		}
	}
}

// TestHandler_Handle_AllOSInstallsEverySupportedOS verifies that in the
// default "every OS" mode a single-source component whose archive bundles
// multiple platforms (e.g. ReGameDLL ships bin/linux32 and bin/win32 inside
// one zip) is installed once per supported OS so both builds land in dist/.
func TestHandler_Handle_AllOSInstallsEverySupportedOS(t *testing.T) {
	rel := entity.Release{TagName: "5.30.0.814", Assets: []entity.Asset{{Name: "regamedll-bin-5.30.0.814.zip", Size: 123, BrowserDownloadURL: "http://example.com/regamedll.zip"}}}
	repo := &fakeReleaseRepo{release: rel}
	getRelHandler := getrelease.NewHandler(repo)
	storage := &fakeStorage{savedPath: "./tmp/regamedll.zip"}
	ins := &fakeInstaller{}

	h := NewHandler(getplan.NewHandler(getRelHandler, nil), storage, ins)

	comp := entity.Component{
		ID:   "regamedll",
		Name: "ReGameDLL",

		Games:       []string{"cstrike"},
		SupportedOS: []entity.OS{entity.OSLinux, entity.OSWin32},
		Sources:     []entity.ComponentSource{{URL: "https://github.com/rehlds/ReGameDLL_CS"}},
	}
	cmd := Command{Components: []entity.Component{comp}}

	results, err := h.Handle(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("unexpected result error: %v", results[0].Err)
	}
	if len(results[0].Archives) != 1 {
		t.Fatalf("expected 1 archive result, got %d", len(results[0].Archives))
	}
	if ins.calls != 2 {
		t.Fatalf("installer calls = %d, want 2 for two supported OSes", ins.calls)
	}
	wantOS := []entity.OS{entity.OSLinux, entity.OSWin32}
	for i, want := range wantOS {
		if ins.bcs[i].TargetOS != want {
			t.Errorf("installer[%d] TargetOS = %q, want %q", i, ins.bcs[i].TargetOS, want)
		}
	}
}

// TestHandler_Handle_ExplicitTargetOSFiltersSources verifies a concrete
// TargetOS downloads only the matching sources.
func TestHandler_Handle_ExplicitTargetOSFiltersSources(t *testing.T) {
	rel := entity.Release{TagName: "1.10.0", Assets: []entity.Asset{{Name: "amxmodx.zip", Size: 123, BrowserDownloadURL: "http://example.com/amxmodx.zip"}}}
	repo := &fakeReleaseRepo{release: rel}
	getRelHandler := getrelease.NewHandler(repo)
	storage := &fakeStorage{savedPath: "./tmp/amxmodx.zip"}
	ins := &fakeInstaller{}

	h := NewHandler(getplan.NewHandler(getRelHandler, nil), storage, ins)

	comp := entity.Component{
		ID:   "amxmodx",
		Name: "AMX Mod X",

		Sources: []entity.ComponentSource{
			{OS: entity.OSLinux, Variant: "base", URL: "https://example.com/base-linux"},
			{OS: entity.OSWin32, Variant: "base", URL: "https://example.com/base-win32"},
		},
	}
	cmd := Command{Components: []entity.Component{comp}, TargetOS: entity.OSWin32}

	results, err := h.Handle(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	res := results[0]
	if len(res.Archives) != 1 {
		t.Fatalf("expected 1 archive result for TargetOS win32, got %d", len(res.Archives))
	}
	if res.Archives[0].Source.Label() != "win32:base" {
		t.Errorf("archive source = %q, want win32:base", res.Archives[0].Source.Label())
	}
	if ins.bc.TargetOS != entity.OSWin32 {
		t.Errorf("installer TargetOS = %q, want win32", ins.bc.TargetOS)
	}
}

func TestHandler_Handle_NoActiveSourcesReportsError(t *testing.T) {
	repo := &fakeReleaseRepo{}
	getRelHandler := getrelease.NewHandler(repo)
	storage := &fakeStorage{}
	h := NewHandler(getplan.NewHandler(getRelHandler, nil), storage, nil)

	comp := entity.Component{ID: "ghost", Name: "Ghost"}
	cmd := Command{Components: []entity.Component{comp}, TargetOS: entity.OSLinux}

	results, err := h.Handle(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("expected recorded error for component without sources, got %+v", results[0])
	}
	if len(results[0].Archives) != 0 {
		t.Errorf("expected no archives for a source-less component, got %d", len(results[0].Archives))
	}
}

func TestHandler_Handle_RemovesDownloadedFileByDefault(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "comp-1.0.zip")
	if err := os.WriteFile(archivePath, []byte("archive"), 0o644); err != nil {
		t.Fatalf("failed to create archive file: %v", err)
	}

	rel := entity.Release{TagName: "v1.0.0", Assets: []entity.Asset{{Name: "comp-1.0.zip", Size: 123, BrowserDownloadURL: "http://example.com/comp-1.0.zip"}}}
	repo := &fakeReleaseRepo{release: rel}
	getRelHandler := getrelease.NewHandler(repo)
	storage := &fakeStorage{savedPath: archivePath}
	ins := &fakeInstaller{}

	h := NewHandler(getplan.NewHandler(getRelHandler, nil), storage, ins)

	comp := entity.Component{ID: "comp", Name: "Comp", Sources: []entity.ComponentSource{{URL: "https://example.com/comp"}}, Games: []string{"cstrike"}, SupportedOS: []entity.OS{"linux"}}
	cmd := Command{Components: []entity.Component{comp}}

	results, err := h.Handle(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("unexpected result error: %v", results[0].Err)
	}
	if _, err := os.Stat(archivePath); !os.IsNotExist(err) {
		if err != nil {
			t.Fatalf("failed to stat archive file: %v", err)
		}
		t.Fatalf("expected archive file to be removed")
	}
}

func TestHandler_Handle_PreserveArchivesKeepsDownloadedFile(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "comp-1.0.zip")
	if err := os.WriteFile(archivePath, []byte("archive"), 0o644); err != nil {
		t.Fatalf("failed to create archive file: %v", err)
	}

	rel := entity.Release{TagName: "v1.0.0", Assets: []entity.Asset{{Name: "comp-1.0.zip", Size: 123, BrowserDownloadURL: "http://example.com/comp-1.0.zip"}}}
	h := NewHandler(getplan.NewHandler(getrelease.NewHandler(&fakeReleaseRepo{release: rel}), nil), &fakeStorage{savedPath: archivePath}, &fakeInstaller{})
	comp := entity.Component{ID: "comp", Name: "Comp", Sources: []entity.ComponentSource{{URL: "https://example.com/comp"}}, Games: []string{"cstrike"}, SupportedOS: []entity.OS{"linux"}}

	results, err := h.Handle(context.Background(), Command{Components: []entity.Component{comp}, PreserveArchives: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("unexpected result error: %v", results[0].Err)
	}
	if _, err := os.Stat(archivePath); err != nil {
		t.Fatalf("expected archive file to be preserved: %v", err)
	}
}

// gatedStorage blocks DownloadAsset for the given sourceIDs until the gate is
// closed, simulating a slow download.
type gatedStorage struct {
	inner   port.FileStorage
	blocked map[string]chan struct{}
}

func (g *gatedStorage) DownloadAsset(ctx context.Context, dir, componentID string, asset entity.Asset, sourceID string, reporter port.ProgressReporter) (string, error) {
	if ch, ok := g.blocked[sourceID]; ok {
		select {
		case <-ch:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return g.inner.DownloadAsset(ctx, dir, componentID, asset, sourceID, reporter)
}

// notifiedStorage closes a channel the first time DownloadAsset is called.
type notifiedStorage struct {
	inner    port.FileStorage
	notified chan struct{}
	once     sync.Once
}

func (n *notifiedStorage) DownloadAsset(ctx context.Context, dir, componentID string, asset entity.Asset, sourceID string, reporter port.ProgressReporter) (string, error) {
	n.once.Do(func() { close(n.notified) })
	return n.inner.DownloadAsset(ctx, dir, componentID, asset, sourceID, reporter)
}

// routerStorage dispatches DownloadAsset per component ID.
type routerStorage struct {
	byID map[string]port.FileStorage
}

func (r *routerStorage) DownloadAsset(ctx context.Context, dir, componentID string, asset entity.Asset, sourceID string, reporter port.ProgressReporter) (string, error) {
	s, ok := r.byID[componentID]
	if !ok {
		return "", fmt.Errorf("no storage for component %s", componentID)
	}
	return s.DownloadAsset(ctx, dir, componentID, asset, sourceID, reporter)
}

// TestHandler_Handle_PartialSourceFailure verifies that a source whose release
// cannot be resolved is recorded as an archive error while the healthy sources
// of the same component are still downloaded and installed.
func TestHandler_Handle_PartialSourceFailure(t *testing.T) {
	rel := entity.Release{TagName: "v1.0.0", Assets: []entity.Asset{{Name: "comp-1.0.zip", Size: 123, BrowserDownloadURL: "http://example.com/comp-1.0.zip"}}}
	repo := &failingReleaseRepo{release: rel, failURL: "https://example.com/bad"}
	getRelHandler := getrelease.NewHandler(repo)
	storage := &fakeStorage{savedPath: "./tmp/comp-1.0.zip"}
	ins := &fakeInstaller{}

	h := NewHandler(getplan.NewHandler(getRelHandler, nil), storage, ins)

	comp := entity.Component{
		ID: "comp", Name: "Comp", Games: []string{"cstrike"}, SupportedOS: []entity.OS{"linux"},
		Sources: []entity.ComponentSource{
			{OS: entity.OSLinux, Variant: "base", URL: "https://example.com/good"},
			{OS: entity.OSLinux, Variant: "cstrike", URL: "https://example.com/bad"},
		},
	}
	results, err := h.Handle(context.Background(), Command{Components: []entity.Component{comp}, TargetOS: entity.OSLinux})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	res := results[0]
	if len(res.Archives) != 2 {
		t.Fatalf("expected 2 archive results, got %d", len(res.Archives))
	}
	if res.Archives[0].Err != nil {
		t.Errorf("healthy source must not fail, got %v", res.Archives[0].Err)
	}
	if res.Archives[0].SavedPath != storage.savedPath {
		t.Errorf("healthy source saved path = %q, want %q", res.Archives[0].SavedPath, storage.savedPath)
	}
	if res.Archives[1].Err == nil {
		t.Errorf("failing source must record an error")
	}
	if res.Err == nil {
		t.Errorf("component result must record the source failure")
	}
	if ins.calls != 1 {
		t.Errorf("installer calls = %d, want 1 (only the healthy source)", ins.calls)
	}
}

// TestHandler_Handle_InstallsInComponentOrder verifies install runs in the
// exact component order given in the command even when a later component
// downloads faster. The shared dist/ tree must never be mutated while another
// component is still downloading (e.g. regamedll installs cstrike/game_init.cfg
// while regamedll_bots patches bot_enable into the same file).
func TestHandler_Handle_InstallsInComponentOrder(t *testing.T) {
	rel := entity.Release{TagName: "v1.0.0", Assets: []entity.Asset{{Name: "comp-1.0.zip", Size: 123, BrowserDownloadURL: "http://example.com/comp-1.0.zip"}}}
	repo := &fakeReleaseRepo{release: rel}
	getRelHandler := getrelease.NewHandler(repo)

	gate := make(chan struct{})
	notified := make(chan struct{})
	storage := &routerStorage{byID: map[string]port.FileStorage{
		"a": &gatedStorage{inner: &fakeStorage{savedPath: "./tmp/a.zip"}, blocked: map[string]chan struct{}{"a": gate}},
		"b": &notifiedStorage{inner: &fakeStorage{savedPath: "./tmp/b.zip"}, notified: notified},
	}}
	ins := &fakeInstaller{}

	h := NewHandler(getplan.NewHandler(getRelHandler, nil), storage, ins)

	compA := entity.Component{ID: "a", Name: "A", Sources: []entity.ComponentSource{{URL: "https://example.com/a"}}, Games: []string{"cstrike"}, SupportedOS: []entity.OS{"linux"}}
	compB := entity.Component{ID: "b", Name: "B", Sources: []entity.ComponentSource{{URL: "https://example.com/b"}}, Games: []string{"cstrike"}, SupportedOS: []entity.OS{"linux"}}
	cmd := Command{Components: []entity.Component{compA, compB}}

	resultsCh := make(chan []Result, 1)
	errCh := make(chan error, 1)
	go func() {
		results, err := h.Handle(context.Background(), cmd)
		resultsCh <- results
		errCh <- err
	}()

	// "b" downloads first, but the install phase must still be waiting
	// for "a" to finish downloading.
	<-notified
	if ins.calls != 0 {
		t.Fatalf("installer ran %d times while a download was still in progress", ins.calls)
	}
	close(gate)

	results := <-resultsCh
	if err := <-errCh; err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 2 || results[0].Err != nil || results[1].Err != nil {
		t.Fatalf("unexpected results: %+v", results)
	}
	if want := []string{"./tmp/a.zip", "./tmp/b.zip"}; !slices.Equal(ins.archives, want) {
		t.Fatalf("install order = %v, want %v", ins.archives, want)
	}
}

// resolvedDownloadHandler wires a plan handler backed by a component resolver
// so commands carrying Requirements can be exercised end to end.
func resolvedDownloadHandler(repo port.ReleaseRepository, components []entity.Component) *Handler {
	resolver, err := entity.NewResolver(components)
	if err != nil {
		panic(err)
	}
	storage := &fakeStorage{savedPath: "./tmp/archive.zip"}
	return NewHandler(getplan.NewHandler(getrelease.NewHandler(repo), resolver), storage, &fakeInstaller{})
}

func TestHandler_Handle_RequirementsResolveDependenciesFirst(t *testing.T) {
	rel := entity.Release{TagName: "v1.0.0", Assets: []entity.Asset{{Name: "comp-1.0.zip", Size: 123, BrowserDownloadURL: "http://example.com/comp-1.0.zip"}}}
	app := entity.Component{ID: "app", Name: "App",
		Sources:  []entity.ComponentSource{{URL: "https://example.com/app"}},
		Versions: entity.ComponentVersions{{Version: "1.0.0", Tag: "v1.0.0", Dependencies: []entity.ComponentDependency{{ID: "dep"}}}},
	}
	dep := entity.Component{ID: "dep", Name: "Dep",
		Sources:  []entity.ComponentSource{{URL: "https://example.com/dep"}},
		Versions: entity.ComponentVersions{{Version: "1.0.0", Tag: "v1.0.0"}},
	}
	h := resolvedDownloadHandler(&fakeReleaseRepo{release: rel}, []entity.Component{app, dep})

	results, err := h.Handle(context.Background(), Command{Requirements: []entity.VersionRequirement{{ID: "app"}}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results (app + transitive dep), got %d", len(results))
	}
	if results[0].Component.ID != "dep" || results[1].Component.ID != "app" {
		t.Fatalf("result order = %q, %q; want dep first (dependencies before dependents)", results[0].Component.ID, results[1].Component.ID)
	}
	for i := range results {
		if results[i].Err != nil {
			t.Errorf("result %d (%s) error = %v", i, results[i].Component.ID, results[i].Err)
		}
	}
}

func TestHandler_Handle_RequirementsResolutionFailureAbortsRun(t *testing.T) {
	h := resolvedDownloadHandler(&fakeReleaseRepo{}, []entity.Component{
		entity.Component{ID: "comp", Name: "Comp", Sources: []entity.ComponentSource{{URL: "https://example.com/comp"}}},
	})

	// An unknown requirement must abort the whole run before any download.
	if _, err := h.Handle(context.Background(), Command{Requirements: []entity.VersionRequirement{{ID: "ghost"}}}); err == nil {
		t.Fatal("expected a resolution error for an unknown requirement")
	}

	// A yanked pin must abort the run as well.
	yanked := []entity.Component{{
		ID: "comp", Name: "Comp",
		Sources: []entity.ComponentSource{{URL: "https://example.com/comp"}},
		Versions: entity.ComponentVersions{
			{Version: "1.0.0"},
			{Version: "2.0.0", Yanked: true},
		},
	}}
	hy := resolvedDownloadHandler(&fakeReleaseRepo{}, yanked)
	if _, err := hy.Handle(context.Background(), Command{Requirements: []entity.VersionRequirement{{ID: "comp", Version: "2.0.0"}}}); err == nil {
		t.Fatal("expected a resolution error for a yanked pin")
	}
}

func TestFailedGameDLLDoesNotInstallItsBots(t *testing.T) {
	root := t.TempDir()
	ins := &fakeInstaller{}
	h := NewHandler(nil, &fakeStorage{savedPath: filepath.Join(root, "bots.zip")}, ins)
	dll := entity.Component{ID: "regamedll"}
	bots := entity.Component{ID: "regamedll_bots", Dependencies: []entity.ComponentDependency{{ID: dll.ID}}}
	plan := entity.DownloadPlan{Components: []entity.ComponentPlan{
		{Component: dll, Err: errors.New("GameDLL failed")},
		{Component: bots, Artifacts: []entity.Artifact{{Name: "bots.zip"}}},
	}}
	results, err := h.HandlePlan(context.Background(), Command{OutputDir: root}, plan)
	if err != nil || ins.called || results[1].Err == nil || results[1].Archives[0].Err == nil {
		t.Fatalf("failed GameDLL should block bot installation: %v, %#v, installed=%v", err, results, ins.called)
	}
}
