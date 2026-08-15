package appservice

import (
	"context"
	"errors"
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
		SupportedOS:  []entity.OS{entity.OSLinux, entity.OSWin32},
		Games:        []string{"cstrike"},
		DownloadPath: "./out",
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
