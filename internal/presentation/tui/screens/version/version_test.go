package version

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
)

func componentWithVersions(t *testing.T) entity.Component {
	t.Helper()
	a, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	components := a.Catalog.Handle(listcomponents.Query{})
	for _, c := range components {
		if len(c.Versions) > 0 {
			return c
		}
	}
	t.Fatal("no component with versions in catalog")
	return entity.Component{}
}

func testComponent(t *testing.T) entity.Component {
	t.Helper()
	return entity.Component{
		ID:   "test",
		Name: "Test Component",
		Versions: entity.ComponentVersions{
			{Version: "1.0.0", Dependencies: []entity.ComponentDependency{{ID: "dep-a"}, {ID: "dep-b"}}},
			{Version: "1.1.0", Dependencies: []entity.ComponentDependency{{ID: "dep-a"}}},
			{Version: "2.0.0", Yanked: true, YankedReason: "broken"},
		},
	}
}

func legacyComponent(t *testing.T) entity.Component {
	t.Helper()
	return entity.Component{
		ID:   "legacy",
		Name: "Legacy Component",
	}
}

func newTestModel(t *testing.T, c entity.Component, pinned string) Model {
	t.Helper()
	m := New(c, pinned)
	m.viewport = shared.Rect{Width: 84, Height: 30}
	m.help.Width = 84
	return m
}

func TestNewVersionScreenShowsLatest(t *testing.T) {
	c := testComponent(t)
	m := newTestModel(t, c, "")

	view := m.View()
	if !strings.Contains(view, "Test Component") {
		t.Errorf("view missing component name")
	}
	if !strings.Contains(view, "1.0.0") {
		t.Errorf("view missing version 1.0.0")
	}
	if !strings.Contains(view, "default") {
		t.Errorf("view missing 'default' label")
	}
}

func TestNewVersionScreenShowsPinned(t *testing.T) {
	c := testComponent(t)
	m := newTestModel(t, c, "1.1.0")

	view := m.View()
	if !strings.Contains(view, "selected") {
		t.Errorf("view missing 'selected' label for pinned version")
	}
	if !strings.Contains(view, "Pinned: 1.1.0") {
		t.Errorf("view missing pinned version in status bar")
	}
}

func TestVersionScreenShowsYanked(t *testing.T) {
	c := testComponent(t)
	m := newTestModel(t, c, "")

	view := m.View()
	if !strings.Contains(view, "yanked") {
		t.Errorf("view missing 'yanked' label")
	}
}

func TestVersionScreenShowsDependencies(t *testing.T) {
	c := testComponent(t)
	m := newTestModel(t, c, "")

	view := m.View()
	if !strings.Contains(view, "dep-a") {
		t.Errorf("view missing dependency dep-a")
	}
	if !strings.Contains(view, "dep-b") {
		t.Errorf("view missing dependency dep-b")
	}
}

func TestVersionScreenLegacyComponent(t *testing.T) {
	c := legacyComponent(t)
	m := newTestModel(t, c, "")

	view := m.View()
	if !strings.Contains(view, "Legacy Component") {
		t.Errorf("view missing component name")
	}
	if !strings.Contains(view, "Default (no version metadata)") {
		t.Errorf("view missing legacy message")
	}
}

func TestVersionScreenEscapeReturnsPinned(t *testing.T) {
	c := testComponent(t)
	m := newTestModel(t, c, "1.0.0")

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("Update(Esc) returned nil cmd")
	}
	msg, ok := cmd().(shared.VersionSelectedMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want shared.VersionSelectedMsg", cmd())
	}
	if msg.ComponentID != "test" {
		t.Errorf("ComponentID = %q, want %q", msg.ComponentID, "test")
	}
	if msg.Version != "1.0.0" {
		t.Errorf("Version = %q, want %q", msg.Version, "1.0.0")
	}
}

func TestVersionScreenEnterSelectsVersion(t *testing.T) {
	c := testComponent(t)
	m := newTestModel(t, c, "")

	// Move to second version
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = mm.(Model)
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Update(Enter) returned nil cmd")
	}
	msg, ok := cmd().(shared.VersionSelectedMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want shared.VersionSelectedMsg", cmd())
	}
	if msg.Version != "1.1.0" {
		t.Errorf("Version = %q, want %q", msg.Version, "1.1.0")
	}
}

func TestVersionScreenSpaceRejectsYankedVersion(t *testing.T) {
	c := testComponent(t)
	m := newTestModel(t, c, "")

	// Place cursor directly on the yanked version (index 2)
	m.table.SetCursor(2)
	m.cursor = 2
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		t.Errorf("Update(Space) on yanked version returned cmd = %v, want nil (yanked should not be selectable)", cmd)
	}
}

func TestVersionScreenViewport(t *testing.T) {
	c := testComponent(t)
	m := newTestModel(t, c, "")

	mm, _ := m.Update(shared.ViewportMsg{Viewport: shared.Rect{Width: 100, Height: 40}, Content: shared.Rect{Width: 100, Height: 40}})
	updated := mm.(Model)
	if updated.viewport.Width != 100 || updated.viewport.Height != 40 {
		t.Errorf("viewport = %dx%d, want 100x40", updated.viewport.Width, updated.viewport.Height)
	}
}

func TestHasVersions(t *testing.T) {
	if !newTestModel(t, testComponent(t), "").hasVersions() {
		t.Error("hasVersions = false, want true for component with versions")
	}
	if newTestModel(t, legacyComponent(t), "").hasVersions() {
		t.Error("hasVersions = true, want false for legacy component")
	}
}

func TestVersionAtCursor(t *testing.T) {
	c := testComponent(t)
	m := newTestModel(t, c, "")

	if v := m.versionAtCursor(); v != "1.0.0" {
		t.Errorf("versionAtCursor = %q, want %q", v, "1.0.0")
	}

	// Move down
	m.table.MoveDown(1)
	m.cursor = m.table.Cursor()
	if v := m.versionAtCursor(); v != "1.1.0" {
		t.Errorf("versionAtCursor after move = %q, want %q", v, "1.1.0")
	}
}

func TestVersionRowsDefaultMark(t *testing.T) {
	c := testComponent(t)
	rows := versionRows(c, "")

	if rows[0][0] != defaultMark {
		t.Errorf("first row marker = %q, want %q", rows[0][0], defaultMark)
	}
	// Second non-yanked should not have default mark
	if rows[1][0] != emptyMark {
		t.Errorf("second row marker = %q, want %q", rows[1][0], emptyMark)
	}
}

func TestVersionRowsPinnedMark(t *testing.T) {
	c := testComponent(t)
	rows := versionRows(c, "1.1.0")

	if rows[1][0] != pinnedMark {
		t.Errorf("second row marker = %q, want %q (pinned)", rows[1][0], pinnedMark)
	}
}

func TestQuitProducesQuitMsg(t *testing.T) {
	c := testComponent(t)
	m := newTestModel(t, c, "")

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil {
		t.Fatal("Update(q) returned nil cmd")
	}
	if _, ok := cmd().(shared.QuitMsg); !ok {
		t.Errorf("cmd() = %T, want shared.QuitMsg", cmd())
	}
}

func TestDownSkipsYankedVersion(t *testing.T) {
	c := testComponent(t)
	m := newTestModel(t, c, "")

	// Cursor starts at 0 (1.0.0, non-yanked). Move down once: should land
	// on 1.1.0 (index 1), skipping nothing because 1.1.0 is not yanked.
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = mm.(Model)
	if m.cursor != 1 {
		t.Errorf("cursor = %d, want 1 after first Down", m.cursor)
	}

	// Move down again: should skip yanked 2.0.0 (index 2) and stay at 1
	// because there is no non-yanked version below.
	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = mm.(Model)
	if m.cursor != 1 {
		t.Errorf("cursor = %d, want 1 (yanked version should be skipped)", m.cursor)
	}
}

func TestUpSkipsYankedVersion(t *testing.T) {
	c := testComponent(t)
	m := newTestModel(t, c, "")

	// Move to index 1 (non-yanked 1.1.0)
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = mm.(Model)

	// Move down — yanked 2.0.0 is skipped, stays at 1
	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = mm.(Model)

	// Move up — should go to index 0 (non-yanked 1.0.0)
	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = mm.(Model)
	if m.cursor != 0 {
		t.Errorf("cursor = %d, want 0 after Up from yanked region", m.cursor)
	}
}
