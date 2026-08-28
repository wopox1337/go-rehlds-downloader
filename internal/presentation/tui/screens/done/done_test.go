package done

import (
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
