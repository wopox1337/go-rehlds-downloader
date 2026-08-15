package getplan

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	getrelease "github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
)

// fakeRepo returns a canned release for any source.
type fakeRepo struct {
	release entity.Release
	err     error
	// recorded stores the sources resolved, in call order, for assertion.
	recorded []entity.ComponentSource
}

func (f *fakeRepo) GetLatestRelease(_ context.Context, _ entity.Component, source entity.ComponentSource) (entity.Release, error) {
	f.recorded = append(f.recorded, source)
	if f.err != nil {
		return entity.Release{}, f.err
	}
	return f.release, nil
}

var _ port.ReleaseRepository = (*fakeRepo)(nil)

func newHandler(repo port.ReleaseRepository) *Handler {
	return NewHandler(getrelease.NewHandler(repo))
}

func TestHandle_PreservesComponentAndSourceOrder(t *testing.T) {
	repo := &fakeRepo{release: entity.Release{
		TagName: "v1.0.0",
		Assets:  []entity.Asset{{Name: "comp-1.0.zip", Size: 123, BrowserDownloadURL: "http://example.com/comp-1.0.zip"}},
	}}
	h := newHandler(repo)

	compA := entity.Component{
		ID: "a", Name: "A", DownloadPath: "./out",
		Sources: []entity.ComponentSource{
			{OS: entity.OSLinux, Variant: "base", URL: "https://example.com/a-linux-base"},
			{OS: entity.OSLinux, Variant: "cstrike", URL: "https://example.com/a-linux-cstrike"},
		},
	}
	compB := entity.Component{
		ID: "b", Name: "B", DownloadPath: "./out",
		Sources: []entity.ComponentSource{{OS: entity.OSWin32, Variant: "base", URL: "https://example.com/b-win32-base"}},
	}

	plan, err := h.Handle(context.Background(), Query{Components: []entity.Component{compA, compB}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(plan.Components) != 2 {
		t.Fatalf("expected 2 component plans, got %d", len(plan.Components))
	}
	if plan.Components[0].Component.ID != "a" || plan.Components[1].Component.ID != "b" {
		t.Fatalf("component order not preserved: %q, %q", plan.Components[0].Component.ID, plan.Components[1].Component.ID)
	}

	got := plan.Components[0].Artifacts
	if len(got) != 2 {
		t.Fatalf("expected 2 artifacts for component a, got %d", len(got))
	}
	want := []string{"linux:base", "linux:cstrike"}
	for i, w := range want {
		if l := got[i].Source.Label(); l != w {
			t.Errorf("artifact[%d] source = %q, want %q", i, l, w)
		}
	}

	if len(plan.Components[1].Artifacts) != 1 {
		t.Fatalf("expected 1 artifact for component b, got %d", len(plan.Components[1].Artifacts))
	}
}

func TestHandle_PopulatesArtifactData(t *testing.T) {
	repo := &fakeRepo{release: entity.Release{
		TagName: "1.10.0",
		Assets:  []entity.Asset{{Name: "amxmodx.zip", Size: 4096, BrowserDownloadURL: "http://example.com/amxmodx.zip"}},
	}}
	h := newHandler(repo)

	comp := entity.Component{
		ID: "amxmodx", Name: "AMX Mod X", DownloadPath: "./out",
		Sources: []entity.ComponentSource{{OS: entity.OSLinux, Variant: "base", URL: "https://example.com/base"}},
	}
	plan, err := h.Handle(context.Background(), Query{Components: []entity.Component{comp}, TargetOS: entity.OSLinux})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	art := plan.Components[0].Artifacts[0]
	if art.Name != "amxmodx.zip" || art.URL != "http://example.com/amxmodx.zip" {
		t.Errorf("artifact name/url = %q/%q", art.Name, art.URL)
	}
	if art.Size != 4096 {
		t.Errorf("artifact size = %d, want 4096", art.Size)
	}
	if art.Version != "1.10.0" {
		t.Errorf("artifact version = %q, want 1.10.0", art.Version)
	}
	if art.OS != entity.OSLinux {
		t.Errorf("artifact OS = %q, want linux", art.OS)
	}
	if got := art.SourceID(comp.ID); got != "amxmodx:linux:base" {
		t.Errorf("artifact SourceID = %q, want amxmodx:linux:base", got)
	}
}

func TestHandle_SourceOSWinsOverTargetOS(t *testing.T) {
	repo := &fakeRepo{release: entity.Release{TagName: "v1", Assets: []entity.Asset{{Name: "x.zip"}}}}
	h := newHandler(repo)

	comp := entity.Component{
		ID: "comp", DownloadPath: "./out",
		Sources: []entity.ComponentSource{{OS: entity.OSWin32, URL: "https://example.com/x"}},
	}
	// An empty TargetOS (download-everything mode) activates every source;
	// the artifact must still carry the source's own OS.
	plan, err := h.Handle(context.Background(), Query{Components: []entity.Component{comp}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if art := plan.Components[0].Artifacts[0]; art.OS != entity.OSWin32 {
		t.Errorf("artifact OS = %q, want win32 (source OS wins)", art.OS)
	}
}

func TestHandle_TargetOSUsedWhenSourceHasNoOS(t *testing.T) {
	repo := &fakeRepo{release: entity.Release{TagName: "v1", Assets: []entity.Asset{{Name: "x.zip"}}}}
	h := newHandler(repo)

	comp := entity.Component{
		ID: "comp", DownloadPath: "./out",
		Sources: []entity.ComponentSource{{URL: "https://example.com/x"}},
	}
	plan, err := h.Handle(context.Background(), Query{Components: []entity.Component{comp}, TargetOS: entity.OSLinux})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if art := plan.Components[0].Artifacts[0]; art.OS != entity.OSLinux {
		t.Errorf("artifact OS = %q, want linux (run target OS)", art.OS)
	}
}

func TestHandle_TargetOSFiltersSources(t *testing.T) {
	repo := &fakeRepo{release: entity.Release{TagName: "v1", Assets: []entity.Asset{{Name: "x.zip"}}}}
	h := newHandler(repo)

	comp := entity.Component{
		ID: "comp", DownloadPath: "./out",
		Sources: []entity.ComponentSource{
			{OS: entity.OSLinux, URL: "https://example.com/linux"},
			{OS: entity.OSWin32, URL: "https://example.com/win32"},
		},
	}
	plan, err := h.Handle(context.Background(), Query{Components: []entity.Component{comp}, TargetOS: entity.OSWin32})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	arts := plan.Components[0].Artifacts
	if len(arts) != 1 {
		t.Fatalf("expected 1 artifact for win32, got %d", len(arts))
	}
	if arts[0].Source.Label() != "win32" {
		t.Errorf("artifact source = %q, want win32", arts[0].Source.Label())
	}
}

func TestHandle_SelectsAssetByPattern(t *testing.T) {
	repo := &fakeRepo{release: entity.Release{
		TagName: "v1",
		Assets: []entity.Asset{
			{Name: "rehlds-debug.7z"},
			{Name: "rehlds-bin-linux.zip"},
			{Name: "rehlds-bin-linux.zip.asc"},
		},
	}}
	h := newHandler(repo)

	comp := entity.Component{
		ID: "rehlds", DownloadPath: "./out",
		Sources: []entity.ComponentSource{{AssetPattern: "rehlds-bin-{{ .OS }}.zip", OS: entity.OSLinux, URL: "https://example.com/rehlds"}},
	}
	plan, err := h.Handle(context.Background(), Query{Components: []entity.Component{comp}, TargetOS: entity.OSLinux})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	art := plan.Components[0].Artifacts[0]
	if art.Name != "rehlds-bin-linux.zip" {
		t.Errorf("pattern selected %q, want rehlds-bin-linux.zip", art.Name)
	}
}

func TestHandle_NoMatchingAssetRecordsFailure(t *testing.T) {
	repo := &fakeRepo{release: entity.Release{TagName: "v1", Assets: []entity.Asset{{Name: "debug.7z"}}}}
	h := newHandler(repo)

	comp := entity.Component{
		ID: "comp", DownloadPath: "./out",
		Sources: []entity.ComponentSource{{AssetPattern: "*.zip", OS: entity.OSLinux, URL: "https://example.com/comp"}},
	}
	plan, err := h.Handle(context.Background(), Query{Components: []entity.Component{comp}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cp := plan.Components[0]
	if len(cp.Artifacts) != 0 {
		t.Fatalf("expected no artifacts, got %d", len(cp.Artifacts))
	}
	if len(cp.Failures) != 1 || cp.Failures[0].Err == nil {
		t.Fatalf("expected one source failure with error, got %+v", cp.Failures)
	}
}

func TestHandle_ResolutionFailureKeepsOtherSources(t *testing.T) {
	repo := &fakeRepo{
		err:     errors.New("network down"),
		release: entity.Release{TagName: "v1", Assets: []entity.Asset{{Name: "x.zip"}}},
	}
	h := newHandler(repo)

	comp := entity.Component{
		ID: "comp", DownloadPath: "./out",
		Sources: []entity.ComponentSource{
			{OS: entity.OSLinux, URL: "https://example.com/linux"},
			{OS: entity.OSWin32, URL: "https://example.com/win32"},
		},
	}
	plan, err := h.Handle(context.Background(), Query{Components: []entity.Component{comp}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cp := plan.Components[0]
	if len(cp.Artifacts) != 0 {
		t.Fatalf("expected no artifacts when every source fails, got %d", len(cp.Artifacts))
	}
	if len(cp.Failures) != 2 {
		t.Fatalf("expected 2 source failures, got %d", len(cp.Failures))
	}
	// Sources must still be recorded in catalog order.
	want := []string{"linux", "win32"}
	var got []string
	for _, f := range cp.Failures {
		got = append(got, f.Source.Label())
	}
	if !slices.Equal(got, want) {
		t.Errorf("failure order = %v, want %v", got, want)
	}
}

func TestHandle_NoActiveSourcesIsComponentError(t *testing.T) {
	h := newHandler(&fakeRepo{})

	comp := entity.Component{ID: "ghost", Name: "Ghost"}
	plan, err := h.Handle(context.Background(), Query{Components: []entity.Component{comp}, TargetOS: entity.OSLinux})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cp := plan.Components[0]
	if cp.Err == nil {
		t.Fatal("expected component-level error for a source-less component")
	}
	if len(cp.Artifacts) != 0 || len(cp.Failures) != 0 {
		t.Fatalf("expected no artifacts/failures for a source-less component, got %d/%d", len(cp.Artifacts), len(cp.Failures))
	}
}

func TestHandle_EmptyQueryErrors(t *testing.T) {
	h := newHandler(&fakeRepo{})
	if _, err := h.Handle(context.Background(), Query{}); err == nil {
		t.Fatal("expected error for empty query")
	}
}
