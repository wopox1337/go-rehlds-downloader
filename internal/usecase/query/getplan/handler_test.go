package getplan

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	getrelease "github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
)

// fakeRepo returns a canned release for any source.
type fakeRepo struct {
	mu      sync.Mutex
	release entity.Release
	err     error
	// recorded stores the sources resolved, in call order, for assertion.
	recorded []entity.ComponentSource
}

func (f *fakeRepo) GetLatestRelease(_ context.Context, _ entity.Component, source entity.ComponentSource) (entity.Release, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recorded = append(f.recorded, source)
	if f.err != nil {
		return entity.Release{}, f.err
	}
	return f.release, nil
}

func (f *fakeRepo) GetReleaseByTag(_ context.Context, _ entity.Component, source entity.ComponentSource, _ string) (entity.Release, error) {
	return f.GetLatestRelease(nil, entity.Component{}, source)
}

var _ port.ReleaseRepository = (*fakeRepo)(nil)

func newHandler(repo port.ReleaseRepository) *Handler {
	return NewHandler(getrelease.NewHandler(repo), nil)
}

// newResolvedHandler wraps a release repository and a component resolver so
// requirements-driven plans can be exercised in isolation from the catalog.
func newResolvedHandler(repo port.ReleaseRepository, components []entity.Component) (*Handler, *entity.Resolver) {
	resolver, err := entity.NewResolver(components)
	if err != nil {
		panic(err)
	}
	return NewHandler(getrelease.NewHandler(repo), resolver), resolver
}

func TestHandle_PreservesComponentAndSourceOrder(t *testing.T) {
	repo := &fakeRepo{release: entity.Release{
		TagName: "v1.0.0",
		Assets:  []entity.Asset{{Name: "comp-1.0.zip", Size: 123, BrowserDownloadURL: "http://example.com/comp-1.0.zip"}},
	}}
	h := newHandler(repo)

	compA := entity.Component{
		ID: "a", Name: "A",
		Sources: []entity.ComponentSource{
			{OS: entity.OSLinux, Variant: "base", URL: "https://example.com/a-linux-base"},
			{OS: entity.OSLinux, Variant: "cstrike", URL: "https://example.com/a-linux-cstrike"},
		},
	}
	compB := entity.Component{
		ID: "b", Name: "B",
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
		ID: "amxmodx", Name: "AMX Mod X",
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
		ID:      "comp",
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
		ID:      "comp",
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
		ID: "comp",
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
		ID:      "rehlds",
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
		ID:      "comp",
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
		ID: "comp",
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

// resolvedComponent builds a component usable by the resolver and the plan:
// a declared version plus a downloadable source.
func resolvedComponent(id, version string) entity.Component {
	return entity.Component{
		ID:       id,
		Name:     id,
		Sources:  []entity.ComponentSource{{URL: "https://example.com/" + id}},
		Versions: entity.ComponentVersions{{Version: version, Tag: version}},
	}
}

func TestHandle_RequirementsOrderByDependencyOrder(t *testing.T) {
	repo := &fakeRepo{release: entity.Release{
		TagName: "v1.0.0",
		Assets:  []entity.Asset{{Name: "comp-1.0.zip", Size: 1, BrowserDownloadURL: "http://example.com/x.zip"}},
	}}
	components := []entity.Component{
		resolvedComponent("app", "1.0.0"),
		resolvedComponent("dep", "1.0.0"),
	}
	// app depends on dep; the plan must order dep first.
	components[0].Versions[0].Dependencies = []entity.ComponentDependency{{ID: "dep"}}

	h, _ := newResolvedHandler(repo, components)
	plan, err := h.Handle(context.Background(), Query{Requirements: []entity.VersionRequirement{{ID: "app"}}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var ids []string
	for _, cp := range plan.Components {
		ids = append(ids, cp.Component.ID)
	}
	if want := []string{"dep", "app"}; !slices.Equal(ids, want) {
		t.Errorf("plan order = %v, want %v (dependencies first)", ids, want)
	}
	if plan.Components[0].Version != "1.0.0" {
		t.Errorf("dep resolved version = %q, want 1.0.0", plan.Components[0].Version)
	}
	if plan.Components[1].Version != "1.0.0" {
		t.Errorf("app resolved version = %q, want 1.0.0", plan.Components[1].Version)
	}
}

func TestHandle_RequirementsFeedPinnedVersionIntoPlan(t *testing.T) {
	repo := &fakeRepo{release: entity.Release{
		TagName: "v2.0.0",
		Assets:  []entity.Asset{{Name: "x.zip", Size: 1, BrowserDownloadURL: "http://example.com/x.zip"}},
	}}
	components := []entity.Component{
		{ID: "comp", Name: "comp",
			Sources:  []entity.ComponentSource{{URL: "https://example.com/comp"}},
			Versions: entity.ComponentVersions{{Version: "1.0.0", Tag: "1.0.0"}, {Version: "2.0.0", Tag: "2.0.0"}},
		},
	}
	h, _ := newResolvedHandler(repo, components)
	plan, err := h.Handle(context.Background(), Query{Requirements: []entity.VersionRequirement{{ID: "comp", Version: "1.0.0"}}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := plan.Components[0].Version; got != "1.0.0" {
		t.Errorf("resolved version = %q, want 1.0.0 (pin)", got)
	}
	// The release tag is the provider's artifact version and stays untouched.
	if got := plan.Components[0].Artifacts[0].Version; got != "v2.0.0" {
		t.Errorf("artifact version = %q, want v2.0.0 (release tag)", got)
	}
}

func TestHandle_RequirementsResolutionFailureAbortsPlan(t *testing.T) {
	h, _ := newResolvedHandler(&fakeRepo{}, []entity.Component{resolvedComponent("app", "1.0.0")})

	// An unknown requirement cannot produce a plan.
	if _, err := h.Handle(context.Background(), Query{Requirements: []entity.VersionRequirement{{ID: "ghost"}}}); err == nil {
		t.Fatal("expected an error for an unknown requirement")
	}

	// A dependency cycle cannot produce a plan either.
	cycle := []entity.Component{
		resolvedComponent("a", "1.0.0"),
		resolvedComponent("b", "1.0.0"),
	}
	cycle[0].Versions[0].Dependencies = []entity.ComponentDependency{{ID: "b"}}
	cycle[1].Versions[0].Dependencies = []entity.ComponentDependency{{ID: "a"}}
	hc, _ := newResolvedHandler(&fakeRepo{}, cycle)
	if _, err := hc.Handle(context.Background(), Query{Requirements: []entity.VersionRequirement{{ID: "a"}}}); err == nil {
		t.Fatal("expected an error for a cyclic dependency graph")
	}
}

func TestHandle_RequirementsWithoutResolverErrors(t *testing.T) {
	h := newHandler(&fakeRepo{})
	if _, err := h.Handle(context.Background(), Query{Requirements: []entity.VersionRequirement{{ID: "app"}}}); err == nil {
		t.Fatal("expected an error when no resolver is wired")
	}
}

func TestHandle_RequirementsTargetIncompatibilityAbortsPlan(t *testing.T) {
	components := []entity.Component{
		{ID: "win_only", Name: "win_only",
			Sources:     []entity.ComponentSource{{URL: "https://example.com/win"}},
			SupportedOS: []entity.OS{entity.OSWin32},
			Versions:    entity.ComponentVersions{{Version: "1.0.0"}},
		},
	}
	h, _ := newResolvedHandler(&fakeRepo{}, components)
	if _, err := h.Handle(context.Background(), Query{
		Requirements: []entity.VersionRequirement{{ID: "win_only"}},
		TargetOS:     entity.OSLinux,
	}); err == nil {
		t.Fatal("expected an error for a requirement incompatible with the target")
	}
}

func TestHandleCarriesExpectedAssetDigest(t *testing.T) {
	const pinned = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	repo := &fakeRepo{release: entity.Release{
		TagName: "v1.0.0",
		Assets:  []entity.Asset{{Name: "fixture.zip", Digest: "sha256:upstream"}},
	}}
	h := newHandler(repo)
	for _, tc := range []struct{ pin, expected string }{
		{"", "sha256:upstream"},
		{pinned, "sha256:" + pinned},
	} {
		component := entity.Component{ID: "test", Name: "Test", Sources: []entity.ComponentSource{{SHA256: tc.pin}}}
		plan, err := h.Handle(context.Background(), Query{Components: []entity.Component{component}})
		if err != nil {
			t.Fatal(err)
		}
		assets := plan.Components[0].Artifacts
		if len(assets) != 1 || assets[0].Digest != tc.expected {
			t.Fatalf("artifacts = %#v; want digest %q", assets, tc.expected)
		}
	}
}

func TestBuildSeriesSharesOneReleaseAcrossAllMatchingSources(t *testing.T) {
	const remote = "https://github.com/alliedmodders/amxmodx"
	component := entity.Component{ID: "amxmodx", Name: "AMX Mod X"}
	repo := &fakeRepo{release: entity.Release{TagName: "1.10.0.5491"}}
	for _, target := range []entity.OS{entity.OSLinux, entity.OSWin32} {
		for _, variant := range []string{"base", "cstrike"} {
			ext := "linux.tar.gz"
			if target == entity.OSWin32 {
				ext = "windows.zip"
			}
			name := "amxmodx-1.10.0-git5491-" + variant + "-" + ext
			component.Sources = append(component.Sources, entity.ComponentSource{URL: remote, Kind: "github", OS: target, Variant: variant, BuildSeries: "1.10.0", AssetPattern: name})
			repo.release.Assets = append(repo.release.Assets, entity.Asset{Name: name, Size: 1, BrowserDownloadURL: remote + "/releases/download/1.10.0.5491/" + name})
		}
	}
	for _, tc := range []struct {
		target entity.OS
		count  int
	}{{entity.OSLinux, 2}, {entity.OSWin32, 2}, {"", 4}} {
		repo.recorded = nil
		plan, err := newHandler(repo).Handle(context.Background(), Query{Components: []entity.Component{component}, TargetOS: tc.target})
		if err != nil || len(plan.Components) != 1 {
			t.Fatalf("plan=%+v error=%v", plan, err)
		}
		p := plan.Components[0]
		if len(repo.recorded) != 1 || len(p.Artifacts) != tc.count || len(p.Failures) != 0 {
			t.Fatalf("target %q: calls=%d artifacts=%d errors=%+v", tc.target, len(repo.recorded), len(p.Artifacts), p.Failures)
		}
		for _, a := range p.Artifacts {
			if a.Version != repo.release.TagName {
				t.Fatal("multiple release tags in one plan")
			}
		}
	}
}

func TestModularOverlayPriorityRespectsDependencies(t *testing.T) {
	item := func(id string, deps ...string) planComponent {
		p := planComponent{component: entity.Component{ID: id}}
		for _, dep := range deps {
			p.dependencies = append(p.dependencies, entity.ResolvedDependency{ID: dep})
		}
		return p
	}
	items := []planComponent{item("hlds"), item("amxmodx"), item("reapi"), item("regamedll", "reapi"), item("regamedll_bots", "regamedll"), item("rehlds")}
	out := prioritizeModularOverlays(items)
	want := []string{"hlds", "rehlds", "reapi", "regamedll", "amxmodx", "regamedll_bots"}
	for i, p := range out {
		if p.component.ID != want[i] {
			t.Fatalf("position %d = %q, want %q", i, p.component.ID, want[i])
		}
	}
}
