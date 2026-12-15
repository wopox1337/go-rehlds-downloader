package selection

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
)

func newTestModel(t *testing.T) Model {
	t.Helper()
	a, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	components := a.Catalog.Handle(listcomponents.Query{})
	m := New(components, nil, nil)
	m.viewport = shared.Rect{Width: 100, Height: 30}
	m.content = shared.Rect{Width: 100, Height: 30}
	m.help.Width = 100
	m.table.SetWidth(shared.TableWidth(100))
	m.table.SetHeight(m.selectionTableHeight())
	return m
}

// TestRowAt verifies that viewport-relative Y coordinates map to the expected
// table rows, taking the header (title + bottom border) into account.
func TestRowAt(t *testing.T) {
	m := newTestModel(t)
	top := 0

	if got := m.rowAt(top); got != -2 {
		t.Errorf("rowAt(header) = %d, want -2 (outside rows)", got)
	}
	if got := m.rowAt(top + 1); got != -1 {
		t.Errorf("rowAt(border) = %d, want -1 (outside rows)", got)
	}
	for i := 0; i < len(m.components); i++ {
		if got := m.rowAt(top + 2 + i); got != i {
			t.Errorf("rowAt(%d) = %d, want %d", top+2+i, got, i)
		}
	}
}

// TestSelectionRows verifies that the selection markers reflect the state.
func TestSelectionRows(t *testing.T) {
	m := newTestModel(t)
	m.selected[0] = true
	m.selected[2] = true
	rows := selectionRows(m.components, m.selected, nil)

	if rows[0][0] != checkedMark {
		t.Errorf("rows[0] marker = %q, want %q", rows[0][0], checkedMark)
	}
	if rows[1][0] != uncheckedMark {
		t.Errorf("rows[1] marker = %q, want %q", rows[1][0], uncheckedMark)
	}
	if rows[2][0] != checkedMark {
		t.Errorf("rows[2] marker = %q, want %q", rows[2][0], checkedMark)
	}
	if rows[0][1] != m.components[0].Name {
		t.Errorf("rows[0] name = %q, want %q", rows[0][1], m.components[0].Name)
	}
}

// TestToggleMarks verifies toggling flips the marker in the table rows.
func TestToggleMarks(t *testing.T) {
	m := newTestModel(t)
	m = m.toggleAt(0)
	if !m.selected[0] {
		t.Error("row 0 should be selected after toggle")
	}
	rows := m.table.Rows()
	if rows[0][0] != checkedMark {
		t.Errorf("rows[0] marker = %q, want %q", rows[0][0], checkedMark)
	}
	m = m.toggleAt(0)
	if m.selected[0] {
		t.Error("row 0 should be deselected after second toggle")
	}
}

// Bulk opt-in keeps clean base unselected; explicit selection is preserved.
func TestSelectAllKeySelectsAddons(t *testing.T) {
	m := newTestModel(t)
	press := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")}
	mm, cmd := m.Update(press)
	if cmd != nil {
		t.Fatalf("Update(a) cmd = %v, want nil", cmd)
	}
	updated := mm.(Model)
	baseIndex := -1
	rows := updated.table.Rows()
	for i, c := range updated.components {
		want := !c.IsServerBase()
		mark := checkedMark
		if !want {
			baseIndex = i
			mark = uncheckedMark
		}
		if updated.selected[i] != want || rows[i][0] != mark {
			t.Errorf("%s selected = %t marked %q; want %t, %q", c.ID, updated.selected[i], rows[i][0], want, mark)
		}
	}
	if baseIndex < 0 {
		t.Fatal("HLDS missing from normal catalog")
	}
	updated = updated.toggleAt(baseIndex)
	mm, _ = updated.Update(press)
	if !mm.(Model).selected[baseIndex] {
		t.Fatal("bulk selection dropped explicitly selected HLDS")
	}
}

// TestDeselectAllKeyClearsSelection verifies that the 'd' key clears every
// selection and refreshes the table rows.
func TestDeselectAllKeyClearsSelection(t *testing.T) {
	m := newTestModel(t)
	m = m.selectAll()
	if m.selectedCount() == 0 {
		t.Fatal("precondition: nothing selected after select all")
	}

	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	if cmd != nil {
		t.Errorf("Update(d) cmd = %v, want nil", cmd)
	}
	updated := mm.(Model)
	if updated.selectedCount() != 0 {
		t.Errorf("selectedCount after deselect all = %d, want 0", updated.selectedCount())
	}
	for i := range updated.components {
		if updated.selected[i] {
			t.Errorf("component %d still selected after deselect all", i)
		}
	}
	rows := updated.table.Rows()
	for i := range rows {
		if rows[i][0] != uncheckedMark {
			t.Errorf("rows[%d] marker = %q, want %q", i, rows[i][0], uncheckedMark)
		}
	}
}

// TestSelectedComponents verifies selectedComponents returns the selected
// components in catalog order without mutating their metadata.
func TestSelectedComponents(t *testing.T) {
	m := newTestModel(t)
	m.selected[0] = true
	m.selected[1] = true
	m.selected[3] = true

	got := m.selectedComponents()
	if len(got) != 3 {
		t.Fatalf("selectedComponents len = %d, want 3", len(got))
	}
	if got[0].ID != m.components[0].ID {
		t.Errorf("first selected = %q, want %q", got[0].ID, m.components[0].ID)
	}
}

// TestEnterConfirmsSelection verifies Enter with a non-empty selection emits
// SelectionConfirmedMsg carrying the full state.
func TestEnterConfirmsSelection(t *testing.T) {
	m := newTestModel(t)
	m.selected[0] = true
	m.selected[2] = true

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Update(Enter) returned nil cmd with selection")
	}
	msg, ok := cmd().(shared.SelectionConfirmedMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want shared.SelectionConfirmedMsg", cmd())
	}
	if !msg.Selected[0] || !msg.Selected[2] {
		t.Errorf("SelectionConfirmedMsg missing selection: %v", msg.Selected)
	}
	if len(msg.Components) != len(m.components) {
		t.Errorf("Components len = %d, want %d", len(msg.Components), len(m.components))
	}
}

// TestEnterIgnoredWithoutSelection verifies Enter does nothing when nothing is
// selected.
func TestEnterIgnoredWithoutSelection(t *testing.T) {
	m := newTestModel(t)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Errorf("Update(Enter) cmd = %v, want nil without selection", cmd)
	}
}

// TestQuitProducesQuitMsg verifies q quits via shared.QuitMsg.
func TestQuitProducesQuitMsg(t *testing.T) {
	m := newTestModel(t)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil {
		t.Fatal("Update(q) returned nil cmd")
	}
	if _, ok := cmd().(shared.QuitMsg); !ok {
		t.Errorf("cmd() = %T, want shared.QuitMsg", cmd())
	}
}

// TestEscEmitsBackToOS verifies esc returns to the OS screen carrying the
// current selection and version requirements.
func TestEscEmitsBackToOS(t *testing.T) {
	m := newTestModel(t)
	m.selected[0] = true
	m.versionRequirements[m.components[0].ID] = "3.8.1.0"

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("Update(Esc) returned nil cmd")
	}
	msg, ok := cmd().(shared.BackToOSMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want shared.BackToOSMsg", cmd())
	}
	if !msg.Selected[0] {
		t.Errorf("BackToOSMsg lost selection: %v", msg.Selected)
	}
	if msg.VersionRequirements[m.components[0].ID] != "3.8.1.0" {
		t.Errorf("BackToOSMsg lost version requirements: %v", msg.VersionRequirements)
	}
}

// TestMouseClickToggles verifies a left click on the selection table toggles
// the hovered row using viewport-relative Y coordinates.
func TestMouseClickToggles(t *testing.T) {
	m := newTestModel(t)
	row := 1
	y := 2 + row

	mm, _ := m.updateMouse(tea.MouseMsg{Type: tea.MouseLeft, Action: tea.MouseActionPress, X: 5, Y: y})
	updated := mm.(Model)

	if !updated.selected[row] {
		t.Errorf("row %d not selected after click", row)
	}
}

// TestMouseWheelScrolls verifies wheel events move the table cursor.
func TestMouseWheelScrolls(t *testing.T) {
	m := newTestModel(t)
	m.table.SetCursor(3)

	mm, _ := m.updateMouse(tea.MouseMsg{Type: tea.MouseWheelDown})
	updated := mm.(Model)
	if updated.table.Cursor() != 4 {
		t.Errorf("cursor after wheel down = %d, want 4", updated.table.Cursor())
	}

	mm, _ = updated.updateMouse(tea.MouseMsg{Type: tea.MouseWheelUp})
	updated = mm.(Model)
	if updated.table.Cursor() != 3 {
		t.Errorf("cursor after wheel up = %d, want 3", updated.table.Cursor())
	}
}

// TestViewportResizesTable verifies ViewportMsg adapts the table.
func TestViewportResizesTable(t *testing.T) {
	m := newTestModel(t)
	m.viewport = shared.Rect{}
	m.table.SetWidth(0)

	mm, cmd := m.Update(shared.ViewportMsg{Viewport: shared.Rect{Width: 100, Height: 30}, Content: shared.Rect{Width: 100, Height: 30}})
	if cmd != nil {
		t.Fatalf("Update(ViewportMsg) cmd = %v, want nil", cmd)
	}
	updated := mm.(Model)
	if updated.viewport.Width != 100 || updated.viewport.Height != 30 {
		t.Errorf("viewport = %dx%d, want 100x30", updated.viewport.Width, updated.viewport.Height)
	}
	if updated.table.Width() != shared.TableWidth(100) {
		t.Errorf("table width = %d, want %d", updated.table.Width(), shared.TableWidth(100))
	}
}

// TestSelectionTableHeightAdapts verifies the table height shrinks with the
// viewport so the component list scrolls instead of overflowing.
func TestSelectionTableHeightAdapts(t *testing.T) {
	m := newTestModel(t)
	m.content.Height = 40
	tall := m.selectionTableHeight()
	m.content.Height = 14
	short := m.selectionTableHeight()

	if short >= tall {
		t.Errorf("selectionTableHeight(14) = %d, want < selectionTableHeight(40) = %d", short, tall)
	}
	if short < 3 {
		t.Errorf("selectionTableHeight(14) = %d, want at least 3", short)
	}
}

// TestSelectionViewLayout ensures the table renders the right header and rows.
func TestSelectionViewLayout(t *testing.T) {
	m := newTestModel(t)
	m.content.Height = 40
	view := m.View()

	if !strings.Contains(view, "Component") {
		t.Errorf("selection view missing table header")
	}
	if !strings.Contains(view, "ReHLDS") {
		t.Errorf("selection view missing component names")
	}
	if !strings.Contains(view, "move up") {
		t.Errorf("selection view missing help footer")
	}
	for i := 1; i < len(m.components); i++ {
		if !strings.Contains(view, m.components[i].Name) {
			t.Errorf("selection view missing %s", m.components[i].Name)
		}
	}
}

// TestScrollHintShowsOnSmallWindows verifies the selection list hints that it
// can be scrolled when the rows do not fit the window.
func TestScrollHintShowsOnSmallWindows(t *testing.T) {
	m := newTestModel(t)
	m.content.Height = 40
	if hint := m.scrollHint(); hint != "" {
		t.Errorf("scrollHint with tall window = %q, want empty", hint)
	}

	m.content.Height = 14
	m.table.SetHeight(m.selectionTableHeight())
	if !m.selectionScrollable() {
		t.Fatal("list should be scrollable on a small window")
	}
	if hint := m.scrollHint(); !strings.Contains(hint, "below") {
		t.Errorf("scrollHint on small window = %q, want a 'below' hint", hint)
	}

	m.table.SetCursor(len(m.components) - 1)
	if hint := m.scrollHint(); !strings.Contains(hint, "above") {
		t.Errorf("scrollHint at list bottom = %q, want an 'above' hint", hint)
	}
}

// TestVersionRequirementsShowsPin verifies version pins appear in component names.
func TestVersionRequirementsShowsPin(t *testing.T) {
	m := newTestModel(t)
	m.versionRequirements[m.components[0].ID] = "3.8.1.0"
	m = m.refreshSelectionRows()

	rows := m.table.Rows()
	if !strings.Contains(rows[0][1], "@3.8.1.0") {
		t.Errorf("first row name = %q, want pin @3.8.1.0", rows[0][1])
	}
}

// TestVersionSelectedMsgUpdatesRequirements verifies VersionSelectedMsg
// updates the version requirements map.
func TestVersionSelectedMsgUpdatesRequirements(t *testing.T) {
	m := newTestModel(t)
	m.selected[0] = true

	_, cmd := m.Update(shared.VersionSelectedMsg{
		ComponentID: m.components[0].ID,
		Version:     "3.8.1.0",
	})
	if cmd != nil {
		t.Errorf("cmd = %v, want nil", cmd)
	}
	if m.versionRequirements[m.components[0].ID] != "3.8.1.0" {
		t.Errorf("versionRequirements = %v", m.versionRequirements)
	}
}

// TestVersionSelectedMsgClearsOnEmpty verifies empty version removes the pin.
func TestVersionSelectedMsgClearsOnEmpty(t *testing.T) {
	m := newTestModel(t)
	m.versionRequirements[m.components[0].ID] = "3.8.1.0"

	_, cmd := m.Update(shared.VersionSelectedMsg{
		ComponentID: m.components[0].ID,
		Version:     "",
	})
	if cmd != nil {
		t.Errorf("cmd = %v, want nil", cmd)
	}
	if _, ok := m.versionRequirements[m.components[0].ID]; ok {
		t.Error("versionRequirements should be cleared for empty version")
	}
}

// TestOpenVersionScreenEmit verifies pressing 'v' emits OpenVersionScreenMsg
// for a component with versions.
func TestOpenVersionScreenEmit(t *testing.T) {
	m := newTestModel(t)
	// Create a new model with a versioned component
	versioned := entity.Component{
		ID:   "versioned",
		Name: "Versioned Component",
		Versions: entity.ComponentVersions{
			{Version: "1.0.0"},
			{Version: "2.0.0"},
		},
	}
	components := append(m.components, versioned)
	m = New(components, nil, nil)
	m.viewport = shared.Rect{Width: 100, Height: 30}
	m.help.Width = 100
	m.table.SetWidth(shared.TableWidth(100))
	m.table.SetHeight(m.selectionTableHeight())
	m.table.SetCursor(len(components) - 1)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	if cmd == nil {
		t.Fatal("Update(v) returned nil cmd for versioned component")
	}
	msg, ok := cmd().(shared.OpenVersionScreenMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want shared.OpenVersionScreenMsg", cmd())
	}
	if msg.ComponentIndex != len(components)-1 {
		t.Errorf("ComponentIndex = %d, want %d", msg.ComponentIndex, len(components)-1)
	}
}

// TestOpenVersionScreenIgnoredForLegacy verifies pressing 'v' does nothing
// for a component without versions.
func TestOpenVersionScreenIgnoredForLegacy(t *testing.T) {
	m := newTestModel(t)
	// Find a legacy component (no versions)
	legacyIdx := -1
	for i, c := range m.components {
		if len(c.Versions) == 0 {
			legacyIdx = i
			break
		}
	}
	if legacyIdx < 0 {
		t.Skip("no legacy component in catalog")
	}
	m.table.SetCursor(legacyIdx)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	if cmd != nil {
		t.Errorf("Update(v) cmd = %v, want nil for legacy component", cmd)
	}
}

// TestSelectionConfirmedCarriesVersionRequirements verifies the confirmation
// message includes version requirements.
func TestSelectionConfirmedCarriesVersionRequirements(t *testing.T) {
	m := newTestModel(t)
	m.selected[0] = true
	m.versionRequirements[m.components[0].ID] = "1.2.3"

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Update(Enter) returned nil cmd")
	}
	msg := cmd().(shared.SelectionConfirmedMsg)
	if msg.VersionRequirements[m.components[0].ID] != "1.2.3" {
		t.Errorf("VersionRequirements = %v", msg.VersionRequirements)
	}
}
