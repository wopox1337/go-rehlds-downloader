package listcomponents

import (
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// fakeCatalog is a minimal port.ComponentCatalog for handler tests.
type fakeCatalog struct {
	components []entity.Component
	games      []entity.Game
	catalogs   []entity.Catalog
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
func (f *fakeCatalog) Catalogs() []entity.Catalog { return f.catalogs }
func (f *fakeCatalog) Profiles() []entity.Profile { return f.profiles }
func (f *fakeCatalog) FindProfile(id string) (entity.Profile, bool) {
	for _, p := range f.profiles {
		if p.ID == id {
			return p, true
		}
	}
	return entity.Profile{}, false
}

func testComponents() []entity.Component {
	return []entity.Component{
		{ID: "cstrike_only", Name: "Cstrike only", Games: []string{"cstrike"}, SupportedOS: []entity.OS{"win32"}},
		{ID: "valve_only", Name: "Valve only", Games: []string{"valve"}, SupportedOS: []entity.OS{"linux"}},
		{ID: "any_game", Name: "Any game", SupportedOS: []entity.OS{"linux", "win32"}},
		{ID: "linux_only", Name: "Linux only", SupportedOS: []entity.OS{"linux"}},
		{ID: "rehlds", Name: "ReHLDS", Games: []string{"valve", "cstrike"}, SupportedOS: []entity.OS{"linux", "win32"}},
	}
}

func TestHandlerListsAllWithoutTarget(t *testing.T) {
	h := NewHandler(&fakeCatalog{components: testComponents()})
	got := h.Handle(Query{})
	if len(got) != 5 {
		t.Fatalf("components = %d, want 5", len(got))
	}
}

func TestHandlerFiltersByGame(t *testing.T) {
	h := NewHandler(&fakeCatalog{components: testComponents()})
	got := h.Handle(Query{TargetGame: "cstrike"})
	want := []string{"cstrike_only", "any_game", "linux_only", "rehlds"}
	if len(got) != len(want) {
		t.Fatalf("components = %d (%v), want %d", len(got), ids(got), len(want))
	}
	for i, w := range want {
		if got[i].ID != w {
			t.Errorf("components[%d].ID = %q, want %q", i, got[i].ID, w)
		}
	}
}

func TestHandlerFiltersByOS(t *testing.T) {
	h := NewHandler(&fakeCatalog{components: testComponents()})
	got := h.Handle(Query{TargetOS: entity.OSLinux})
	want := []string{"valve_only", "any_game", "linux_only", "rehlds"}
	if len(got) != len(want) {
		t.Fatalf("components = %d (%v), want %d", len(got), ids(got), len(want))
	}
	for i, w := range want {
		if got[i].ID != w {
			t.Errorf("components[%d].ID = %q, want %q", i, got[i].ID, w)
		}
	}
}

func TestHandlerFiltersByGameAndOS(t *testing.T) {
	h := NewHandler(&fakeCatalog{components: testComponents()})
	got := h.Handle(Query{TargetGame: "valve", TargetOS: entity.OSWin32})
	want := []string{"any_game", "rehlds"}
	if len(got) != len(want) {
		t.Fatalf("components = %d (%v), want %d", len(got), ids(got), len(want))
	}
	for i, w := range want {
		if got[i].ID != w {
			t.Errorf("components[%d].ID = %q, want %q", i, got[i].ID, w)
		}
	}
}

func TestHandlerGames(t *testing.T) {
	games := []entity.Game{
		{ID: "valve", Name: "Half-Life"},
		{ID: "cstrike", Name: "Counter-Strike 1.6"},
	}
	h := NewHandler(&fakeCatalog{games: games})
	got := h.Games()
	if len(got) != 2 || got[0].ID != "valve" || got[1].ID != "cstrike" {
		t.Fatalf("Games() = %+v, want valve then cstrike", got)
	}
}

func ids(components []entity.Component) []string {
	out := make([]string, len(components))
	for i, c := range components {
		out[i] = c.ID
	}
	return out
}
