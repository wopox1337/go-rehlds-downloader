package done

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
	downloadcmd "github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
)

func newTestModel(t *testing.T) Model {
	t.Helper()
	a, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	components := a.Catalog.Handle(listcomponents.Query{})
	return New(nil, nil, components, time.Second)
}

// TestResultsTableRows verifies the done-screen table lists successes and
// failures.
func TestResultsTableRows(t *testing.T) {
	m := newTestModel(t)
	m.components = m.components[:2]
	m.results = []downloadcmd.Result{
		{Component: m.components[0], Archives: []downloadcmd.ArchiveResult{{Artifact: entity.Artifact{Version: "1.2.3"}, SavedPath: "./rehlds_output/a.zip"}}},
	}

	view := m.View()
	if !strings.Contains(view, "✓ OK") {
		t.Errorf("results table missing success row: %q", view)
	}
	if !strings.Contains(view, "a.zip") {
		t.Errorf("results table missing saved file name: %q", view)
	}
	if !strings.Contains(view, "✗ FAIL") {
		t.Errorf("results table missing failed row: %q", view)
	}
}

// TestResultsTablePerComponentErrors verifies that a partially successful run
// keeps the completed components as OK and shows the reason per failed row
// instead of a single global error.
func TestResultsTablePerComponentErrors(t *testing.T) {
	m := newTestModel(t)
	m.components = m.components[:3]
	m.results = []downloadcmd.Result{
		{Component: m.components[0], Archives: []downloadcmd.ArchiveResult{{Artifact: entity.Artifact{Version: "1.2.3"}, SavedPath: "./rehlds_output/a.zip"}}},
		{Component: m.components[1], Archives: []downloadcmd.ArchiveResult{{Err: errorString("ReAPI: context canceled")}}},
	}

	view := m.View()
	if !strings.Contains(view, "✓ OK") {
		t.Errorf("results table missing OK row for completed component: %q", view)
	}
	if !strings.Contains(view, "ReAPI: context canceled") {
		t.Errorf("results table missing per-row error: %q", view)
	}
	if !strings.Contains(view, "✗ FAIL") {
		t.Errorf("results table missing FAIL row: %q", view)
	}
}

// TestResultsTableInterrupted verifies an interrupted (cancelled) run reports
// every component: OK for the ones already saved and FAIL for the rest.
func TestResultsTableInterrupted(t *testing.T) {
	m := newTestModel(t)
	m.components = m.components[:3]
	m.results = []downloadcmd.Result{
		{Component: m.components[0], Archives: []downloadcmd.ArchiveResult{{Artifact: entity.Artifact{Version: "1.2.3"}, SavedPath: "./rehlds_output/a.zip"}}},
		{Component: m.components[1], Archives: []downloadcmd.ArchiveResult{{Err: errorString("ReGameDLL: context canceled")}}},
	}

	view := m.View()
	if !strings.Contains(view, "✓ OK") {
		t.Errorf("results table missing OK row for finished component: %q", view)
	}
	if !strings.Contains(view, "ReGameDLL: context canceled") {
		t.Errorf("results table missing failed component error: %q", view)
	}
	if !strings.Contains(view, "✗ FAIL") {
		t.Errorf("results table missing FAIL rows: %q", view)
	}
}

// TestResultsTableFitsNarrowWidth verifies the "Saved to" column is not
// truncated on an 80-column terminal.
func TestResultsTableFitsNarrowWidth(t *testing.T) {
	m := newTestModel(t)
	m.viewport = shared.Rect{Width: 80, Height: 24}
	m.components = []entity.Component{{ID: "rechecker", Name: "ReChecker"}}
	m.results = []downloadcmd.Result{
		{
			Component: entity.Component{ID: "rechecker", Name: "ReChecker"},
			Archives: []downloadcmd.ArchiveResult{
				{Artifact: entity.Artifact{Version: "3.8.1.0"}, SavedPath: "./rehlds_output/rechecker_3.8.1.0.zip"},
			},
		},
	}

	view := m.View()
	if !strings.Contains(view, "Details") {
		t.Errorf("results table missing 'Details' header at width 80")
	}
	if !strings.Contains(view, "rechecker_3.8.1.0.zip") {
		t.Errorf("results table missing saved file name at width 80:\n%s", view)
	}
}

// TestDoneViewAnyKeyExits verifies the done screen announces that any key exits.
func TestDoneViewAnyKeyExits(t *testing.T) {
	m := newTestModel(t)
	view := m.View()
	if !strings.Contains(view, "any key to exit") {
		t.Errorf("done view missing exit hint: %q", view)
	}
}

// TestAnyKeyExits verifies a key press quits via shared.QuitMsg.
func TestAnyKeyExits(t *testing.T) {
	m := newTestModel(t)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Update(Enter) returned nil cmd")
	}
	if _, ok := cmd().(shared.QuitMsg); !ok {
		t.Errorf("cmd() = %T, want shared.QuitMsg", cmd())
	}
}

// TestMouseClickExits verifies a left click quits via shared.QuitMsg.
func TestMouseClickExits(t *testing.T) {
	m := newTestModel(t)

	_, cmd := m.Update(tea.MouseEvent{Type: tea.MouseLeft, Action: tea.MouseActionPress})
	if cmd == nil {
		t.Fatal("Update(click) returned nil cmd")
	}
	if _, ok := cmd().(shared.QuitMsg); !ok {
		t.Errorf("cmd() = %T, want shared.QuitMsg", cmd())
	}
}

// errorString is a minimal error implementation for test fixtures.
type errorString string

func (e errorString) Error() string { return string(e) }

// doneWithResults builds the done model with a summary and a results table of
// the given size so a small window has to scroll.
func doneWithResults(t *testing.T, n int) Model {
	t.Helper()
	a, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	components := a.Catalog.Handle(listcomponents.Query{})[:n]
	results := make([]downloadcmd.Result, 0, n)
	for i, c := range components {
		results = append(results, downloadcmd.Result{
			Component: c,
			Archives:  []downloadcmd.ArchiveResult{{Artifact: entity.Artifact{Version: fmt.Sprintf("%d.0.0", i), Size: 1024}, SavedPath: fmt.Sprintf("./rehlds_output/%s.zip", c.ID)}},
		})
	}
	return New(results, nil, components, time.Second)
}

// TestDoneScrollHint verifies a small content window turns the results list
// scrollable and shows a hint pointing at hidden rows.
func TestDoneScrollHint(t *testing.T) {
	m := doneWithResults(t, 6)
	mm, _ := m.Update(shared.ViewportMsg{
		Viewport: shared.Rect{Width: 100, Height: 5},
		Content:  shared.Rect{Width: 100, Height: 5},
	})
	m = mm.(Model)

	view := m.View()
	if !strings.Contains(view, "▼") {
		t.Errorf("done view with a small window missing scroll hint: %q", view)
	}
	if !strings.Contains(view, m.components[0].Name) {
		t.Errorf("done view should show the first component: %q", view)
	}
}

// TestDoneScrollDown verifies Down moves the window so later rows appear, and
// that the quit-on-any-key behavior is preserved for other keys.
func TestDoneScrollDown(t *testing.T) {
	m := doneWithResults(t, 6)
	mm, _ := m.Update(shared.ViewportMsg{
		Viewport: shared.Rect{Width: 100, Height: 5},
		Content:  shared.Rect{Width: 100, Height: 5},
	})
	m = mm.(Model)

	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = mm.(Model)
	if cmd != nil {
		t.Errorf("Down should scroll, not quit (cmd = %v)", cmd)
	}
	view := m.View()
	if !strings.Contains(view, m.components[1].Name) {
		t.Errorf("after Down the done view should show the second component: %q", view)
	}
	if strings.Contains(view, m.components[0].Name) {
		t.Errorf("after Down the first row should be scrolled out: %q", view)
	}
}

// TestDoneMouseWheelScrolls verifies the wheel moves the results window.
func TestDoneMouseWheelScrolls(t *testing.T) {
	m := doneWithResults(t, 6)
	mm, _ := m.Update(shared.ViewportMsg{
		Viewport: shared.Rect{Width: 100, Height: 5},
		Content:  shared.Rect{Width: 100, Height: 5},
	})
	m = mm.(Model)

	mm, cmd := m.Update(tea.MouseEvent{Type: tea.MouseWheelDown})
	m = mm.(Model)
	if cmd != nil {
		t.Errorf("wheel-down should scroll, not quit (cmd = %v)", cmd)
	}
	if !strings.Contains(m.View(), m.components[1].Name) {
		t.Errorf("after wheel-down the done view should show the second component: %q", m.View())
	}
}
