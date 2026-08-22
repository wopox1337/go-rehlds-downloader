package appservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeManifest(t *testing.T, doc string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "server.yaml")
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return path
}

const profileCatalog = `
catalog:
  id: extra
games:
  - id: cstrike
    name: Counter-Strike 1.6
components:
  - id: rehlds
    name: ReHLDS
    sources:
      - kind: github
        url: https://github.com/dreamstalker/rehlds
  - id: reapi
    name: ReAPI
    versions:
      - version: "1.2.133"
      - version: "1.10.0"
    sources:
      - kind: github
        url: https://github.com/rehlds/reapi
profiles:
  - id: minimal
    components:
      - rehlds
      - reapi@1.2.133
`

func newProfileService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	catalogPath := filepath.Join(dir, "extra.yaml")
	if err := os.WriteFile(catalogPath, []byte(profileCatalog), 0o644); err != nil {
		t.Fatalf("write catalog: %v", err)
	}
	svc, err := New(Options{Catalogs: []string{catalogPath}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}

func TestDesiredStateExplicitOnly(t *testing.T) {
	svc := newTestService(t)
	path := writeManifest(t, "schema_version: 1\ncomponents:\n  - rehlds\n")

	state, err := svc.DesiredState(context.Background(), ManifestRequest{Path: path})
	if err != nil {
		t.Fatalf("DesiredState: %v", err)
	}
	if len(state.Requirements) != 1 || state.Requirements[0].ID != "rehlds" || state.Requirements[0].Source != "manifest" {
		t.Errorf("state = %+v", state)
	}
	if state.TargetOS != "" || state.TargetGame != "" {
		t.Errorf("target = %q/%q, want empty", state.TargetOS, state.TargetGame)
	}
}

func TestDesiredStateProfileOnlyAndMixed(t *testing.T) {
	svc := newProfileService(t)

	// Profile-only: qualified secondary ids surface verbatim.
	path := writeManifest(t, "schema_version: 1\ngame: cstrike\nplatform: linux\nprofile: extra:minimal\n")
	state, err := svc.DesiredState(context.Background(), ManifestRequest{Path: path})
	if err != nil {
		t.Fatalf("profile-only DesiredState: %v", err)
	}
	wantIDs := []string{"extra:rehlds", "extra:reapi"}
	if len(state.Requirements) != len(wantIDs) {
		t.Fatalf("requirements = %+v, want %v", state.Requirements, wantIDs)
	}
	for i, id := range wantIDs {
		if state.Requirements[i].ID != id || state.Requirements[i].Source != "profile:extra:minimal" {
			t.Errorf("requirement #%d = %+v, want %s from the profile", i, state.Requirements[i], id)
		}
	}
	if state.TargetGame != "cstrike" || state.TargetOS != "linux" {
		t.Errorf("target = %q/%q", state.TargetGame, state.TargetOS)
	}

	// Mixed: explicit entry overrides the profile pin wholesale.
	path = writeManifest(t, `schema_version: 1
profile: extra:minimal
components:
  - id: extra:reapi
    constraint: "^1.10.0"
`)
	state, err = svc.DesiredState(context.Background(), ManifestRequest{Path: path})
	if err != nil {
		t.Fatalf("mixed DesiredState: %v", err)
	}
	var reapi *ResolveRequirement
	for i := range state.Requirements {
		if state.Requirements[i].ID == "extra:reapi" {
			reapi = &state.Requirements[i]
		}
	}
	if reapi == nil || reapi.Version != "" || reapi.Constraint != "^1.10.0" || reapi.Source != "manifest" {
		t.Errorf("overridden reapi = %+v, want explicit constraint winning wholesale", reapi)
	}
}

func TestResolveManifestReturnsConcreteVersions(t *testing.T) {
	svc := newProfileService(t)
	path := writeManifest(t, "schema_version: 1\nprofile: extra:minimal\n")

	resolution, err := svc.ResolveManifest(context.Background(), ManifestRequest{Path: path})
	if err != nil {
		t.Fatalf("ResolveManifest: %v", err)
	}
	if got := resolution.Components["extra:rehlds"].Version; got != "" {
		t.Errorf("latest-only component resolved to %q, want \"\"", got)
	}
	if got := resolution.Components["extra:reapi"].Version; got != "1.2.133" {
		t.Errorf("pinned component resolved to %q, want 1.2.133", got)
	}
	if len(resolution.Order) != 2 {
		t.Errorf("order = %v, want both components resolved", resolution.Order)
	}

	// Inline contents parse without touching the filesystem.
	resolution, err = svc.ResolveManifest(context.Background(), ManifestRequest{
		Path:     "inline.yaml",
		Contents: []byte("schema_version: 1\ncomponents:\n  - extra:rehlds\n"),
	})
	if err != nil {
		t.Fatalf("inline ResolveManifest: %v", err)
	}
	if _, ok := resolution.Components["extra:rehlds"]; !ok {
		t.Errorf("resolution missing extra:rehlds: %+v", resolution.Components)
	}
}

func TestManifestRequestsFailTyped(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	// Neither path nor contents.
	_, err := svc.DesiredState(ctx, ManifestRequest{})
	if !errors.Is(err, ErrInvalidManifest) {
		t.Errorf("empty request error = %v, want ErrInvalidManifest", err)
	}

	// Malformed document.
	_, err = svc.DesiredState(ctx, ManifestRequest{Contents: []byte("schema_version: 99\n")})
	if !errors.Is(err, ErrInvalidManifest) {
		t.Errorf("bad schema error = %v, want ErrInvalidManifest", err)
	}

	// Unknown profile reference.
	svc2 := newProfileService(t)
	_, err = svc2.DesiredState(ctx, ManifestRequest{Contents: []byte("schema_version: 1\nprofile: nope\n")})
	if !errors.Is(err, ErrUnknownProfile) {
		t.Errorf("unknown profile error = %v, want ErrUnknownProfile", err)
	}

	// Unknown game reference.
	_, err = svc2.DesiredState(ctx, ManifestRequest{Contents: []byte("schema_version: 1\ngame: quake\ncomponents:\n  - extra:rehlds\n")})
	if !errors.Is(err, ErrUnknownGame) {
		t.Errorf("unknown game error = %v, want ErrUnknownGame", err)
	}
}
