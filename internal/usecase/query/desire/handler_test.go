package desire

import (
	"context"
	"errors"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// fakeCatalog is a minimal port.ComponentCatalog for handler tests.
type fakeCatalog struct {
	components []entity.Component
	games      []entity.Game
	profiles   []entity.Profile
}

func (f *fakeCatalog) List() []entity.Component { return f.components }
func (f *fakeCatalog) Games() []entity.Game     { return f.games }
func (f *fakeCatalog) FindByID(id string) (entity.Component, bool) {
	for _, c := range f.components {
		if c.ID == id {
			return c, true
		}
	}
	return entity.Component{}, false
}
func (f *fakeCatalog) Catalogs() []entity.Catalog { return nil }
func (f *fakeCatalog) Profiles() []entity.Profile { return f.profiles }
func (f *fakeCatalog) FindProfile(id string) (entity.Profile, bool) {
	for _, p := range f.profiles {
		if p.ID == id {
			return p, true
		}
	}
	return entity.Profile{}, false
}

func testCatalog() *fakeCatalog {
	return &fakeCatalog{
		games:    []entity.Game{{ID: "cstrike", Name: "Counter-Strike 1.6"}, {ID: "valve", Dir: "valve"}},
		profiles: []entity.Profile{{ID: "minimal", Requirements: []entity.ComponentRequirement{{ID: "rehlds"}, {ID: "reapi"}}}},
	}
}

func manifestWith(components ...entity.ComponentRequirement) entity.Manifest {
	return entity.Manifest{
		SchemaVersion: entity.ManifestSchemaVersion,
		Components:    components,
	}
}

func TestHandleExplicitOnly(t *testing.T) {
	h := NewHandler(testCatalog())
	res, err := h.Handle(context.Background(), manifestWith(
		entity.ComponentRequirement{ID: "rehlds"},
		entity.ComponentRequirement{ID: "amxmodx", Version: "1.8.2"},
	))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if len(res.Requirements) != 2 || res.Requirements[0].ID != "rehlds" || res.Requirements[1].Version != "1.8.2" {
		t.Errorf("requirements = %+v", res.Requirements)
	}
	if res.TargetOS != "" || res.TargetGame.ID != "" {
		t.Errorf("target = %+v/%+v, want no constraints", res.TargetOS, res.TargetGame)
	}
}

func TestHandleProfileOnly(t *testing.T) {
	h := NewHandler(testCatalog())
	m := entity.Manifest{
		SchemaVersion: entity.ManifestSchemaVersion,
		Game:          "cstrike",
		Platform:      entity.OSLinux,
		Profile:       "minimal",
	}
	res, err := h.Handle(context.Background(), m)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if len(res.Requirements) != 2 || res.Requirements[0].Source != "profile:minimal" {
		t.Errorf("requirements = %+v, want profile-sourced entries", res.Requirements)
	}
	if res.TargetGame.ID != "cstrike" || res.TargetGame.Name != "Counter-Strike 1.6" {
		t.Errorf("game = %+v, want the resolved catalog entry", res.TargetGame)
	}
	if res.TargetOS != entity.OSLinux {
		t.Errorf("os = %q", res.TargetOS)
	}
}

func TestHandleProfilePlusExplicit(t *testing.T) {
	h := NewHandler(testCatalog())
	m := entity.Manifest{
		SchemaVersion: entity.ManifestSchemaVersion,
		Profile:       "minimal",
		Components:    []entity.ComponentRequirement{{ID: "reapi", Version: "1.2.133"}, {ID: "metamod_r"}},
	}
	res, err := h.Handle(context.Background(), m)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	// Deterministic merge order: rehlds (profile-only), reapi (explicit wins,
	// keeps position), metamod_r (explicit-only appended).
	wantIDs := []string{"rehlds", "reapi", "metamod_r"}
	if len(res.Requirements) != len(wantIDs) {
		t.Fatalf("requirements = %d entries, want %d", len(res.Requirements), len(wantIDs))
	}
	for i, id := range wantIDs {
		if res.Requirements[i].ID != id {
			t.Errorf("requirement #%d = %q, want %q", i, res.Requirements[i].ID, id)
		}
	}
	if res.Requirements[1].Version != "1.2.133" || res.Requirements[1].Source != "manifest" {
		t.Errorf("reapi = %+v, want explicit pin winning wholesale", res.Requirements[1])
	}
}

func TestHandleUnknownProfileAndGame(t *testing.T) {
	h := NewHandler(testCatalog())

	m := entity.Manifest{SchemaVersion: entity.ManifestSchemaVersion, Profile: "nope"}
	_, err := h.Handle(context.Background(), m)
	if !errors.Is(err, entity.ErrUnknownProfile) {
		t.Errorf("profile error = %v, want ErrUnknownProfile", err)
	}

	m = manifestWith(entity.ComponentRequirement{ID: "rehlds"})
	m.Game = "quake"
	_, err = h.Handle(context.Background(), m)
	if !errors.Is(err, entity.ErrUnknownGame) {
		t.Errorf("game error = %v, want ErrUnknownGame", err)
	}
}

func TestHandleRejectsInvalidManifest(t *testing.T) {
	h := NewHandler(testCatalog())
	_, err := h.Handle(context.Background(), entity.Manifest{})
	if !errors.Is(err, entity.ErrInvalidManifest) {
		t.Errorf("error = %v, want ErrInvalidManifest", err)
	}
}

func TestHandleHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h := NewHandler(testCatalog())
	_, err := h.Handle(ctx, manifestWith(entity.ComponentRequirement{ID: "rehlds"}))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}
