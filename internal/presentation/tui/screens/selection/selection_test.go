package selection

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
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
	m := New(components, nil, a.DefaultOutPath)
	m.width = 100
	m.height = 30
	m.help.Width = 100
	m.table.SetWidth(shared.TableWidth(100))
	m.table.SetHeight(m.selectionTableHeight())
	return m
}

// TestRowAt verifies that terminal Y coordinates map to the expected table
// rows, taking the header (title + bottom border) into account.
func TestRowAt(t *testing.T) {
	m := newTestModel(t)
	top := m.selectionTableTop()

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
	rows := selectionRows(m.components, m.selected)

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

// TestSelectedComponents verifies the output path is injected into selected
// components.
func TestSelectedComponents(t *testing.T) {
	m := newTestModel(t)
	m.selected[0] = true
	m.selected[1] = true
	m.selected[3] = true

	got := m.selectedComponents()
	if len(got) != 3 {
		t.Fatalf("selectedComponents len = %d, want 3", len(got))
	}
	for _, c := range got {
		if c.DownloadPath != m.outputPath {
			t.Errorf("component %s DownloadPath = %q, want %q", c.ID, c.DownloadPath, m.outputPath)
		}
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

// TestMouseClickToggles verifies a left click on the selection table toggles
// the hovered row using terminal Y coordinates.
func TestMouseClickToggles(t *testing.T) {
	m := newTestModel(t)
	row := 1
	y := m.selectionTableTop() + 2 + row

	mm, _ := m.updateMouse(tea.MouseEvent{Type: tea.MouseLeft, Action: tea.MouseActionPress, X: 5, Y: y})
	updated := mm.(Model)

	if !updated.selected[row] {
		t.Errorf("row %d not selected after click", row)
	}
}

// TestMouseWheelScrolls verifies wheel events move the table cursor.
func TestMouseWheelScrolls(t *testing.T) {
	m := newTestModel(t)
	m.table.SetCursor(3)

	mm, _ := m.updateMouse(tea.MouseEvent{Type: tea.MouseWheelDown})
	updated := mm.(Model)
	if updated.table.Cursor() != 4 {
		t.Errorf("cursor after wheel down = %d, want 4", updated.table.Cursor())
	}

	mm, _ = updated.updateMouse(tea.MouseEvent{Type: tea.MouseWheelUp})
	updated = mm.(Model)
	if updated.table.Cursor() != 3 {
		t.Errorf("cursor after wheel up = %d, want 3", updated.table.Cursor())
	}
}

// TestWindowSizeResizesTable verifies WindowSizeMsg adapts the table.
func TestWindowSizeResizesTable(t *testing.T) {
	m := newTestModel(t)
	m.width = 0
	m.height = 0

	mm, cmd := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if cmd != nil {
		t.Fatalf("Update(WindowSizeMsg) cmd = %v, want nil", cmd)
	}
	updated := mm.(Model)
	if updated.width != 100 || updated.height != 30 {
		t.Errorf("size = %dx%d, want 100x30", updated.width, updated.height)
	}
	if updated.table.Width() != shared.TableWidth(100) {
		t.Errorf("table width = %d, want %d", updated.table.Width(), shared.TableWidth(100))
	}
}

// TestSelectionTableHeightAdapts verifies the table height shrinks with the
// window so the component list scrolls instead of overflowing.
func TestSelectionTableHeightAdapts(t *testing.T) {
	m := newTestModel(t)
	m.height = 40
	tall := m.selectionTableHeight()
	m.height = 14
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
	view := m.View()

	if !strings.Contains(view, "Component") {
		t.Errorf("selection view missing table header")
	}
	if !strings.Contains(view, "ReHLDS") {
		t.Errorf("selection view missing component names")
	}
	if strings.Contains(view, m.outputPath) {
		t.Errorf("selection view should not show the output path")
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
	m.height = 40
	if hint := m.scrollHint(); hint != "" {
		t.Errorf("scrollHint with tall window = %q, want empty", hint)
	}

	m.height = 14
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
