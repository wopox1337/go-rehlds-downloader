package appservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	svc, err := New(Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}

func TestNewAndListComponents(t *testing.T) {
	svc := newTestService(t)

	components, err := svc.ListComponents(context.Background())
	if err != nil {
		t.Fatalf("ListComponents: %v", err)
	}
	if len(components) == 0 {
		t.Fatal("ListComponents returned no components")
	}
	if svc.DefaultOutputPath() == "" {
		t.Error("DefaultOutputPath is empty")
	}

	ids := make(map[string]bool, len(components))
	for _, c := range components {
		ids[c.ID] = true
		if c.Name == "" {
			t.Errorf("component %q has empty name", c.ID)
		}
		if len(c.Sources) == 0 {
			t.Errorf("component %q has no sources", c.ID)
		}
	}
	for _, want := range []string{"rehlds", "regamedll", "reapi", "amxmodx"} {
		if !ids[want] {
			t.Errorf("catalog missing component %q", want)
		}
	}
}

func TestPlanValidation(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	cases := []struct {
		name string
		req  PlanRequest
		want error
	}{
		{"empty components", PlanRequest{}, ErrNoComponents},
		{"whitespace components", PlanRequest{ComponentIDs: []string{"  "}}, ErrNoComponents},
		{"unknown component", PlanRequest{ComponentIDs: []string{"does-not-exist"}}, ErrComponentNotFound},
		{"invalid OS", PlanRequest{ComponentIDs: []string{"rehlds"}, TargetOS: "plan9"}, ErrInvalidTargetOS},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.Plan(ctx, tc.req); !errors.Is(err, tc.want) {
				t.Errorf("Plan(%v) error = %v, want %v", tc.req, err, tc.want)
			}
		})
	}
}

func TestInstallValidation(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	cases := []struct {
		name string
		req  InstallRequest
		want error
	}{
		{"empty components", InstallRequest{}, ErrNoComponents},
		{"unknown component", InstallRequest{ComponentIDs: []string{"does-not-exist"}}, ErrComponentNotFound},
		{"invalid OS", InstallRequest{ComponentIDs: []string{"rehlds"}, TargetOS: "plan9"}, ErrInvalidTargetOS},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.Install(ctx, tc.req, nil); !errors.Is(err, tc.want) {
				t.Errorf("Install error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestGetReleaseValidation(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	if _, err := svc.GetRelease(ctx, GetReleaseRequest{ComponentID: "does-not-exist"}); !errors.Is(err, ErrComponentNotFound) {
		t.Errorf("GetRelease error = %v, want ErrComponentNotFound", err)
	}
	if _, err := svc.GetRelease(ctx, GetReleaseRequest{ComponentID: "rehlds", TargetOS: "plan9"}); !errors.Is(err, ErrInvalidTargetOS) {
		t.Errorf("GetRelease error = %v, want ErrInvalidTargetOS", err)
	}
}

func TestNormalizeTargetOS(t *testing.T) {
	cases := []struct {
		raw     string
		want    entity.OS
		wantErr bool
	}{
		{"", "", false},
		{"  ", "", false},
		{"linux", entity.OSLinux, false},
		{"LINUX", entity.OSLinux, false},
		{"win32", entity.OSWin32, false},
		{"windows", entity.OSWin32, false},
		{"plan9", "", true},
	}
	for _, tc := range cases {
		got, err := normalizeTargetOS(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("normalizeTargetOS(%q) error = nil, want error", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Errorf("normalizeTargetOS(%q): %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("normalizeTargetOS(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestFromComponentMapping(t *testing.T) {
	comp := entity.Component{
		ID:   "amxmodx",
		Name: "AMX Mod X",
		Kind: entity.ComponentKind("mod"),
		Sources: []entity.ComponentSource{{
			Kind:         entity.SourceKind("github"),
			URL:          "https://example.com/amxmodx.zip",
			OS:           entity.OSLinux,
			Variant:      "base",
			AssetPattern: "amxmodx-{{.OS}}",
		}},
		SupportedOS: []entity.OS{entity.OSLinux, entity.OSWin32},
		Games:       []string{"cstrike"},
		Versions: entity.ComponentVersions{{
			Version: "1.10.0",
			Name:    "Latest",
			Dependencies: []entity.ComponentDependency{
				{ID: "metamod_r"},
				{ID: "reapi", Optional: true},
			},
			Description: "stable line",
		}},
	}

	dto := fromComponent(comp)
	if dto.ID != "amxmodx" || dto.Name != "AMX Mod X" || dto.Kind != "mod" {
		t.Errorf("fromComponent header mismatch: %+v", dto)
	}
	if len(dto.SupportedOS) != 2 || dto.SupportedOS[0] != "linux" || dto.SupportedOS[1] != "win32" {
		t.Errorf("fromComponent SupportedOS = %v", dto.SupportedOS)
	}
	if len(dto.Games) != 1 || dto.Games[0] != "cstrike" {
		t.Errorf("fromComponent Games = %v", dto.Games)
	}
	if len(dto.Versions) != 1 {
		t.Fatalf("fromComponent Versions = %d, want 1", len(dto.Versions))
	}
	v := dto.Versions[0]
	if v.ID != "1.10.0" || v.Name != "Latest" || v.Description != "stable line" {
		t.Errorf("fromComponent version = %+v", v)
	}
	if len(v.Dependencies) != 2 || v.Dependencies[0].ID != "metamod_r" || !v.Dependencies[1].Optional {
		t.Errorf("fromComponent version dependencies = %+v", v.Dependencies)
	}
	if len(dto.Sources) != 1 {
		t.Fatalf("fromComponent Sources = %d, want 1", len(dto.Sources))
	}
	src := dto.Sources[0]
	if src.Kind != "github" || src.OS != "linux" || src.Variant != "base" || src.AssetPattern != "amxmodx-{{.OS}}" {
		t.Errorf("fromComponent source = %+v", src)
	}

	back := toSource(src)
	if back.Kind != entity.SourceKind("github") || back.OS != entity.OSLinux || back.Variant != "base" {
		t.Errorf("toSource round trip = %+v", back)
	}
}

func TestFromResultsAggregatesErrors(t *testing.T) {
	results := []download.Result{{
		Component: entity.Component{ID: "rehlds", Name: "ReHLDS"},
		Archives: []download.ArchiveResult{{
			Source:   entity.ComponentSource{OS: entity.OSLinux},
			Artifact: entity.Artifact{Version: "3.8.1.0", Size: 1024},
			Err:      errors.New("boom"),
		}},
		Err: errors.New("boom"),
	}}

	out := fromResults(results)
	if len(out.Components) != 1 {
		t.Fatalf("Components = %d, want 1", len(out.Components))
	}
	cr := out.Components[0]
	if len(cr.Archives) != 1 {
		t.Fatalf("Archives = %d, want 1", len(cr.Archives))
	}
	ar := cr.Archives[0]
	if ar.Artifact.Version != "3.8.1.0" || ar.Source.OS != "linux" || ar.Err == nil {
		t.Errorf("archive result = %+v", ar)
	}
	if out.Err == nil {
		t.Error("Err = nil, want aggregated failure")
	}
}

func TestFromPlanPreservesFailures(t *testing.T) {
	failureErr := errors.New("nope")
	plan := entity.DownloadPlan{Components: []entity.ComponentPlan{{
		Component: entity.Component{ID: "rehlds", Name: "ReHLDS"},
		Artifacts: []entity.Artifact{{Name: "rehlds.zip", URL: "https://x/z", Size: 1, Version: "1.0", OS: entity.OSLinux}},
		Failures:  []entity.SourceFailure{{Source: entity.ComponentSource{OS: entity.OSWin32}, Err: failureErr}},
	}}}

	out := fromPlan(plan)
	if len(out.Components) != 1 {
		t.Fatalf("Components = %d, want 1", len(out.Components))
	}
	pc := out.Components[0]
	if len(pc.Artifacts) != 1 || pc.Artifacts[0].Name != "rehlds.zip" {
		t.Errorf("artifacts = %+v", pc.Artifacts)
	}
	if len(pc.Failures) != 1 || !errors.Is(pc.Failures[0].Err, failureErr) {
		t.Errorf("failures = %+v", pc.Failures)
	}
}

func TestWrapReporter(t *testing.T) {
	var got []ProgressEvent
	reporter := wrapReporter(func(ev ProgressEvent) {
		got = append(got, ev)
	})
	reporter("rehlds", 5, 10, "Installing...")

	if len(got) != 1 {
		t.Fatalf("events = %d, want 1", len(got))
	}
	ev := got[0]
	if ev.SourceID != "rehlds" || ev.Downloaded != 5 || ev.Total != 10 || ev.Status != "Installing..." {
		t.Errorf("event = %+v", ev)
	}

	if wrapReporter(nil) != nil {
		t.Error("wrapReporter(nil) must return nil")
	}
}

func TestNewWithAdditionalCatalog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "csdm.yaml")
	contents := `catalog:
  id: csdm
  name: CSDM
  description: Counter-Strike Deathmatch
components:
  - id: csdm_mod
    name: CSDM
    sources:
      - url: https://example.com/csdm.zip
`
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write catalog: %v", err)
	}

	svc, err := New(Options{Catalogs: []string{path}})
	if err != nil {
		t.Fatalf("New with catalog: %v", err)
	}
	ctx := context.Background()

	catalogs, err := svc.ListCatalogs(ctx)
	if err != nil {
		t.Fatalf("ListCatalogs: %v", err)
	}
	if len(catalogs) != 2 {
		t.Fatalf("catalogs = %d, want 2", len(catalogs))
	}
	if catalogs[0].ID != "" || catalogs[0].SourceKind != "embedded" {
		t.Errorf("primary catalog = %+v, want bare embedded catalog", catalogs[0])
	}
	if catalogs[1].ID != "csdm" || catalogs[1].Name != "CSDM" || catalogs[1].SourceKind != "local" {
		t.Errorf("secondary catalog = %+v", catalogs[1])
	}

	components, err := svc.ListComponents(ctx)
	if err != nil {
		t.Fatalf("ListComponents: %v", err)
	}
	var csdm *Component
	for i := range components {
		if components[i].ID == "csdm:csdm_mod" {
			csdm = &components[i]
		}
	}
	if csdm == nil {
		t.Fatalf("expected qualified component csdm:csdm_mod, got %+v", components)
	}
	if csdm.CatalogID != "csdm" {
		t.Errorf("CatalogID = %q, want csdm", csdm.CatalogID)
	}
	// Bare primary ids stay reachable.
	if _, err := svc.lookupComponents([]string{"rehlds"}); err != nil {
		t.Errorf("bare primary id lookup: %v", err)
	}
	// Qualified secondary ids resolve through the service.
	if _, err := svc.lookupComponents([]string{"csdm:csdm_mod"}); err != nil {
		t.Errorf("qualified secondary id lookup: %v", err)
	}
}

func TestNewRejectsInvalidCatalog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(path, []byte("components: [not: valid: :::"), 0o644); err != nil {
		t.Fatalf("write catalog: %v", err)
	}

	_, err := New(Options{Catalogs: []string{path}})
	if !errors.Is(err, ErrInvalidCatalog) {
		t.Fatalf("err = %v, want ErrInvalidCatalog", err)
	}
}

func TestNewRejectsSecondaryWithoutID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "no-id.yaml")
	contents := `components:
  - id: csdm_mod
    name: CSDM
    sources:
      - url: https://example.com/csdm.zip
`
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write catalog: %v", err)
	}

	_, err := New(Options{Catalogs: []string{path}})
	if !errors.Is(err, ErrMissingCatalogID) {
		t.Fatalf("err = %v, want ErrMissingCatalogID", err)
	}
}

func TestFromComponentMapsCatalogID(t *testing.T) {
	comp := entity.Component{ID: "csdm:csdm_mod", Name: "CSDM", CatalogID: "csdm"}
	dto := fromComponent(comp)
	if dto.ID != "csdm:csdm_mod" || dto.CatalogID != "csdm" {
		t.Errorf("fromComponent CatalogID mapping = %+v", dto)
	}
}

func TestListGames(t *testing.T) {
	svc := newTestService(t)
	games, err := svc.ListGames(context.Background())
	if err != nil {
		t.Fatalf("ListGames: %v", err)
	}
	if len(games) == 0 {
		t.Fatal("ListGames returned no games")
	}
	// The embedded catalog declares no games registry, so the effective list
	// is derived from component declarations: cstrike first, then czero and
	// valve (catalog order).
	ids := make([]string, len(games))
	for i, g := range games {
		ids[i] = g.ID
		if g.GameDir() == "" {
			t.Errorf("game %q has empty GameDir", g.ID)
		}
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			t.Errorf("duplicate game %q", id)
		}
		seen[id] = true
	}
	for _, want := range []string{"cstrike", "czero", "valve"} {
		if !seen[want] {
			t.Errorf("ListGames missing %q (got %v)", want, ids)
		}
	}
	if games[0].ID != "cstrike" {
		t.Errorf("games[0].ID = %q, want cstrike", games[0].ID)
	}
}

func TestListComponentsForTarget(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	// No target: every component is compatible.
	avail, err := svc.ListComponentsForTarget(ctx, Target{})
	if err != nil {
		t.Fatalf("ListComponentsForTarget: %v", err)
	}
	if len(avail) == 0 {
		t.Fatal("no components listed")
	}
	for _, a := range avail {
		if !a.Compatible || a.IncompatibilityReason != "" {
			t.Errorf("component %q should be compatible without a target, got %+v", a.Component.ID, a)
		}
	}

	// Half-Life target: cstrike-only components are disabled with a reason,
	// the game-agnostic amxmodx/metamod_r stay available.
	avail, err = svc.ListComponentsForTarget(ctx, Target{GameID: "valve"})
	if err != nil {
		t.Fatalf("ListComponentsForTarget: %v", err)
	}
	byID := make(map[string]ComponentAvailability, len(avail))
	for _, a := range avail {
		byID[a.Component.ID] = a
	}
	if byID["rehlds"].Compatible {
		t.Errorf("rehlds should be incompatible with valve, got %+v", byID["rehlds"])
	}
	if byID["rehlds"].IncompatibilityReason == "" {
		t.Error("rehlds must carry an incompatibility reason for valve")
	}
	if !byID["amxmodx"].Compatible {
		t.Errorf("amxmodx should be compatible with valve, got %+v", byID["amxmodx"])
	}
}

func TestListComponentsForTargetValidatesTarget(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	if _, err := svc.ListComponentsForTarget(ctx, Target{GameID: "quake"}); !errors.Is(err, ErrUnknownGame) {
		t.Errorf("unknown game error = %v, want ErrUnknownGame", err)
	}
	if _, err := svc.ListComponentsForTarget(ctx, Target{Platform: "plan9"}); !errors.Is(err, ErrInvalidTargetOS) {
		t.Errorf("invalid OS error = %v, want ErrInvalidTargetOS", err)
	}
}

func TestPlanRejectsUnknownGame(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.Plan(context.Background(), PlanRequest{ComponentIDs: []string{"rehlds"}, TargetGame: "quake"})
	if !errors.Is(err, ErrUnknownGame) {
		t.Errorf("Plan error = %v, want ErrUnknownGame", err)
	}
}

func TestInstallRejectsUnknownGame(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.Install(context.Background(), InstallRequest{ComponentIDs: []string{"rehlds"}, TargetGame: "quake"}, nil)
	if !errors.Is(err, ErrUnknownGame) {
		t.Errorf("Install error = %v, want ErrUnknownGame", err)
	}
}

func TestPlanRejectsIncompatibleTarget(t *testing.T) {
	svc := newTestService(t)
	// rehlds declares games: [cstrike] only, so a Half-Life target must be
	// rejected before any resolution (no network in this test).
	_, err := svc.Plan(context.Background(), PlanRequest{
		ComponentIDs: []string{"rehlds"},
		TargetOS:     "linux",
		TargetGame:   "valve",
	})
	if !errors.Is(err, ErrIncompatibleTarget) {
		t.Errorf("Plan error = %v, want ErrIncompatibleTarget", err)
	}
}

func TestInstallRejectsIncompatibleTarget(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.Install(context.Background(), InstallRequest{
		ComponentIDs: []string{"rehlds"},
		TargetOS:     "linux",
		TargetGame:   "valve",
	}, nil)
	if !errors.Is(err, ErrIncompatibleTarget) {
		t.Errorf("Install error = %v, want ErrIncompatibleTarget", err)
	}
}

// writeVersionedCatalog writes a secondary catalog with version metadata so
// resolution can be exercised in isolation from the network.
func writeVersionedCatalog(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "testmods.yaml")
	contents := `catalog:
  id: testmods
  name: Test Mods
components:
  - id: app
    name: App
    sources:
      - url: https://example.com/app.zip
    versions:
      - version: "1.0.0"
      - version: "2.0.0"
        dependencies:
          - id: testmods:lib
            constraint: "^2.0.0"
      - version: "3.0.0"
        dependencies:
          - id: testmods:lib
            constraint: ">=2.0.0"
  - id: lib
    name: Lib
    sources:
      - url: https://example.com/lib.zip
    versions:
      - version: "1.5.0"
      - version: "2.0.0"
      - version: "2.5.0"
      - version: "9.9.9"
        yanked: true
        yanked_reason: broken builds
  - id: lonely
    name: Lonely
    sources:
      - url: https://example.com/lonely.zip
    versions:
      - version: "1.0.0"
      - version: "2.0.0"
  - id: cycle_a
    name: Cycle A
    sources:
      - url: https://example.com/cycle_a.zip
    versions:
      - version: "1.0.0"
        dependencies:
          - id: testmods:cycle_b
  - id: cycle_b
    name: Cycle B
    sources:
      - url: https://example.com/cycle_b.zip
    versions:
      - version: "1.0.0"
        dependencies:
          - id: testmods:cycle_a
`
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write catalog: %v", err)
	}
	return path
}

func newVersionedService(t *testing.T) *Service {
	t.Helper()
	svc, err := New(Options{Catalogs: []string{writeVersionedCatalog(t)}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}

func TestResolveValidation(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	cases := []struct {
		name    string
		req     ResolveRequest
		want    error
		wantErr bool
	}{
		{"empty requirements", ResolveRequest{}, ErrNoComponents, false},
		{"whitespace requirement id", ResolveRequest{Requirements: []ResolveRequirement{{ID: "  "}}}, nil, true},
		{"unknown game", ResolveRequest{Requirements: []ResolveRequirement{{ID: "rehlds"}}, TargetGame: "quake"}, ErrUnknownGame, false},
		{"invalid OS", ResolveRequest{Requirements: []ResolveRequirement{{ID: "rehlds"}}, TargetOS: "plan9"}, ErrInvalidTargetOS, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Resolve(ctx, tc.req)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Resolve(%+v): expected an error, got nil", tc.req)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Errorf("Resolve(%+v) error = %v, want %v", tc.req, err, tc.want)
			}
		})
	}
}

func TestResolveLatestOnlyComponent(t *testing.T) {
	svc := newTestService(t)
	res, err := svc.Resolve(context.Background(), ResolveRequest{
		Requirements: []ResolveRequirement{{ID: "  rehlds  "}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(res.Components) != 1 || len(res.Order) != 1 || res.Order[0] != "rehlds" {
		t.Errorf("Resolution = %+v, want a single rehlds entry", res)
	}
	rc := res.Components["rehlds"]
	if rc.Version == "" || rc.Pinned {
		t.Errorf("rehlds = %+v, want the resolved latest version (3.15.0.896) unpinned", rc)
	}
	if rc.Version != "3.15.0.896" {
		t.Errorf("Version = %q, want 3.15.0.896 (highest non-yanked declared)", rc.Version)
	}
}

func TestResolveWithVersionsAndDependencies(t *testing.T) {
	svc := newVersionedService(t)
	res, err := svc.Resolve(context.Background(), ResolveRequest{
		Requirements: []ResolveRequirement{{ID: "testmods:app"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	// app selects the highest non-yanked version (3.0.0), which requires lib
	// >=2.0.0; lib selects its highest matching version (2.5.0, the yanked
	// 9.9.9 is skipped). Dependencies come before dependents in Order.
	if want := []string{"testmods:lib", "testmods:app"}; !reflect.DeepEqual(res.Order, want) {
		t.Errorf("Order = %v, want %v", res.Order, want)
	}
	app := res.Components["testmods:app"]
	if app.Version != "3.0.0" || app.Pinned {
		t.Errorf("app = %+v, want 3.0.0 unpinned", app)
	}
	lib := res.Components["testmods:lib"]
	if lib.Version != "2.5.0" {
		t.Errorf("lib = %+v, want 2.5.0", lib)
	}
	if len(app.Dependencies) != 1 {
		t.Fatalf("app.Dependencies = %+v, want one resolved dependency", app.Dependencies)
	}
	dep := app.Dependencies[0]
	if dep.ID != "testmods:lib" || dep.Version != "2.5.0" || dep.Constraint != ">=2.0.0" || dep.Optional {
		t.Errorf("app.Dependencies[0] = %+v", dep)
	}
}

func TestResolveWithPinnedVersion(t *testing.T) {
	svc := newVersionedService(t)
	res, err := svc.Resolve(context.Background(), ResolveRequest{
		Requirements: []ResolveRequirement{{ID: "testmods:app", Version: "2.0.0"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	app := res.Components["testmods:app"]
	if app.Version != "2.0.0" || !app.Pinned {
		t.Errorf("app = %+v, want pinned 2.0.0", app)
	}
	// ^2.0.0 admits 2.0.0 and 2.5.0; the highest wins.
	if lib := res.Components["testmods:lib"]; lib.Version != "2.5.0" {
		t.Errorf("lib = %+v, want 2.5.0", lib)
	}
}

func TestResolveFailures(t *testing.T) {
	svc := newVersionedService(t)
	ctx := context.Background()

	cases := []struct {
		name string
		req  ResolveRequest
		want error
	}{
		{"unknown component", ResolveRequest{Requirements: []ResolveRequirement{{ID: "ghost"}}}, ErrUnknownComponent},
		{"unknown qualified component", ResolveRequest{Requirements: []ResolveRequirement{{ID: "testmods:ghost"}}}, ErrUnknownComponent},
		{"version not found", ResolveRequest{Requirements: []ResolveRequirement{{ID: "testmods:app", Version: "5.0.0"}}}, ErrVersionNotFound},
		{"yanked version", ResolveRequest{Requirements: []ResolveRequirement{{ID: "testmods:lib", Version: "9.9.9"}}}, ErrVersionYanked},
		{"conflicting constraints", ResolveRequest{Requirements: []ResolveRequirement{
			{ID: "testmods:app", Version: "2.0.0"},
			{ID: "testmods:lib", Version: "1.5.0"},
		}}, ErrUnsatisfiable},
		{"dependency cycle", ResolveRequest{Requirements: []ResolveRequirement{{ID: "testmods:cycle_a"}}}, ErrDependencyCycle},
		{"incompatible target", ResolveRequest{Requirements: []ResolveRequirement{{ID: "rehlds"}}, TargetGame: "valve"}, ErrIncompatibleTarget},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Resolve(ctx, tc.req)
			if !errors.Is(err, tc.want) {
				t.Errorf("Resolve(%+v) error = %v, want %v", tc.req, err, tc.want)
			}
		})
	}
}

func TestResolveCancellation(t *testing.T) {
	svc := newTestService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := svc.Resolve(ctx, ResolveRequest{Requirements: []ResolveRequirement{{ID: "rehlds"}}})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Resolve error = %v, want context.Canceled", err)
	}
}

func TestPlanWithRequirementsValidation(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	cases := []struct {
		name    string
		req     PlanRequest
		want    error
		wantErr bool
	}{
		{"no input", PlanRequest{}, ErrNoComponents, false},
		{"empty requirements", PlanRequest{Requirements: []ResolveRequirement{}}, ErrNoComponents, false},
		{"blank requirement id", PlanRequest{Requirements: []ResolveRequirement{{ID: "  "}}}, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Plan(ctx, tc.req)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Plan(%+v): expected an error, got nil", tc.req)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Errorf("Plan(%+v) error = %v, want %v", tc.req, err, tc.want)
			}
		})
	}
}

func TestPlanWithRequirementsRejectsUnknownBeforeNetwork(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.Plan(context.Background(), PlanRequest{
		Requirements: []ResolveRequirement{{ID: "ghost"}},
	})
	if !errors.Is(err, ErrUnknownComponent) {
		t.Errorf("Plan error = %v, want ErrUnknownComponent (no network)", err)
	}
}

func TestInstallWithRequirementsRejectsUnknownBeforeNetwork(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.Install(context.Background(), InstallRequest{
		Requirements: []ResolveRequirement{{ID: "ghost"}},
	}, nil)
	if !errors.Is(err, ErrUnknownComponent) {
		t.Errorf("Install error = %v, want ErrUnknownComponent (no network)", err)
	}
}

func TestResolveExplanationsPopulated(t *testing.T) {
	svc := newVersionedService(t)
	res, err := svc.Resolve(context.Background(), ResolveRequest{
		Requirements: []ResolveRequirement{{ID: "testmods:app"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(res.Explanations) == 0 {
		t.Fatal("Explanations is empty")
	}

	// app is directly requested.
	appExpl, ok := res.Explanations["testmods:app"]
	if !ok {
		t.Fatal("Explanations missing testmods:app")
	}
	if appExpl.Origin != OriginRequested {
		t.Errorf("app Origin = %v, want OriginRequested", appExpl.Origin)
	}
	if appExpl.Reason != ReasonHighestSemver {
		t.Errorf("app Reason = %v, want ReasonHighestSemver", appExpl.Reason)
	}

	// lib is a required dependency.
	libExpl, ok := res.Explanations["testmods:lib"]
	if !ok {
		t.Fatal("Explanations missing testmods:lib")
	}
	if libExpl.Origin != OriginRequiredDependency {
		t.Errorf("lib Origin = %v, want OriginRequiredDependency", libExpl.Origin)
	}
}

func TestResolveExplanationsWithPin(t *testing.T) {
	svc := newVersionedService(t)
	res, err := svc.Resolve(context.Background(), ResolveRequest{
		Requirements: []ResolveRequirement{{ID: "testmods:app", Version: "2.0.0"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	appExpl := res.Explanations["testmods:app"]
	if appExpl.Reason != ReasonPinned {
		t.Errorf("app Reason = %v, want ReasonPinned", appExpl.Reason)
	}
	if !res.Components["testmods:app"].Pinned {
		t.Error("app Pinned = false, want true")
	}
}

func TestResolveExplanationsLatestOnly(t *testing.T) {
	svc := newVersionedService(t)
	// "testmods:lonely" has declared versions — not latest-only. Use the
	// writeVersionedCatalog helper but add a latest-only component.
	path := filepath.Join(t.TempDir(), "latestonly.yaml")
	contents := `catalog:
  id: latestonly
  name: Latest Only
components:
  - id: bare
    name: Bare
    sources:
      - url: https://example.com/bare.zip
`
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write catalog: %v", err)
	}
	svc, err := New(Options{Catalogs: []string{path}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	res, err := svc.Resolve(context.Background(), ResolveRequest{
		Requirements: []ResolveRequirement{{ID: "latestonly:bare"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	expl, ok := res.Explanations["latestonly:bare"]
	if !ok {
		t.Fatal("Explanations missing latestonly:bare")
	}
	if expl.Reason != ReasonImplicitLatest {
		t.Errorf("Reason = %v, want ReasonImplicitLatest", expl.Reason)
	}
	if len(expl.RejectedCandidates) != 0 {
		t.Errorf("RejectedCandidates = %+v, want empty", expl.RejectedCandidates)
	}
}

func TestResolveExplanationsConstraintSources(t *testing.T) {
	svc := newVersionedService(t)
	// testmods:app 3.0.0 requires testmods:lib >=2.0.0.
	// The explanation for lib should carry a ConstraintSource from app.
	res, err := svc.Resolve(context.Background(), ResolveRequest{
		Requirements: []ResolveRequirement{{ID: "testmods:app"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	libExpl, ok := res.Explanations["testmods:lib"]
	if !ok {
		t.Fatal("Explanations missing testmods:lib")
	}
	if len(libExpl.ConstraintSources) == 0 {
		t.Fatal("lib ConstraintSources is empty, want at least one from app")
	}
	found := false
	for _, cs := range libExpl.ConstraintSources {
		if cs.From == "testmods:app" && cs.Constraint == ">=2.0.0" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("lib ConstraintSources = %+v, want a source from testmods:app with >=2.0.0", libExpl.ConstraintSources)
	}
}
