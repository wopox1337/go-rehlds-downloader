package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
)

func newTestModel(t *testing.T) model {
	t.Helper()
	a, err := app.New()
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	m := newModel(context.Background(), a)
	m.width = 100
	m.height = 30
	m.table.SetWidth(tableWidth(100))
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
	rows := selectionRows(m.components, m.selected, m.outputPath)

	if rows[0][0] != "●" {
		t.Errorf("rows[0] marker = %q, want ●", rows[0][0])
	}
	if rows[1][0] != "○" {
		t.Errorf("rows[1] marker = %q, want ○", rows[1][0])
	}
	if rows[2][0] != "●" {
		t.Errorf("rows[2] marker = %q, want ●", rows[2][0])
	}
	if rows[0][1] != m.components[0].Name {
		t.Errorf("rows[0] name = %q, want %q", rows[0][1], m.components[0].Name)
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

// TestSpringProgressAnimates verifies the built-in spring animation advances
// the visible progress when driven by FrameMsg commands.
func TestSpringProgressAnimates(t *testing.T) {
	p := newProgressModel(40)
	cmd := p.SetPercent(1.0)

	for i := 0; i < 60; i++ {
		if cmd == nil {
			break
		}
		msg := cmd()
		fm, ok := msg.(progress.FrameMsg)
		if !ok {
			t.Fatalf("cmd returned %T, want progress.FrameMsg", msg)
		}
		np, next := p.Update(fm)
		p = np.(progress.Model)
		cmd = next
	}

	view := p.View()
	if !strings.Contains(view, "█") {
		t.Errorf("spring animation never filled the bar: %q", view)
	}
}

// TestSpringProgressSettles verifies that a bar reaches equilibrium and stops
// producing frames once it arrives at the target.
func TestSpringProgressSettles(t *testing.T) {
	p := newProgressModel(40)
	cmd := p.SetPercent(1.0)

	var frames int
	for i := 0; i < 2000; i++ {
		if cmd == nil {
			break
		}
		msg := cmd()
		fm, ok := msg.(progress.FrameMsg)
		if !ok {
			t.Fatalf("cmd returned %T, want progress.FrameMsg", msg)
		}
		np, next := p.Update(fm)
		p = np.(progress.Model)
		cmd = next
		frames++
	}
	if cmd != nil {
		t.Errorf("spring kept animating after equilibrium (frames=%d)", frames)
	}
}

// TestDownloadState verifies the aggregate progress helpers.
func TestDownloadState(t *testing.T) {
	m := newTestModel(t)
	m.downloads = map[string]*componentProgress{
		"a": {progress: newProgressModel(40), total: 100, downloaded: 100},
		"b": {progress: newProgressModel(40), total: 100, downloaded: 50},
		"c": {progress: newProgressModel(40), total: 0, downloaded: 0},
	}

	if got := m.downloadsDoneCount(); got != 1 {
		t.Errorf("downloadsDoneCount = %d, want 1", got)
	}
}

// TestOverallPercent verifies the aggregate target percentage.
func TestOverallPercent(t *testing.T) {
	m := newTestModel(t)
	m.downloads = map[string]*componentProgress{
		"a": {progress: newProgressModel(40)},
		"b": {progress: newProgressModel(40)},
	}
	m.downloads["a"].progress.SetPercent(1.0)
	m.downloads["b"].progress.SetPercent(0.5)

	if got := m.overallPercent(); got != 0.75 {
		t.Errorf("overallPercent = %v, want 0.75", got)
	}
}

// TestResultsTableRows verifies the done-screen table lists successes and
// failures.
func TestResultsTableRows(t *testing.T) {
	m := newTestModel(t)
	m.lastComponents = []entity.Component{m.components[0], m.components[1]}
	m.results = []download.Result{
		{Component: m.components[0], Release: entity.Release{TagName: "1.2.3"}, SavedPath: "./rehlds_output/a.zip"},
	}

	view := m.resultsTable().View()
	if !strings.Contains(view, "✓ OK") {
		t.Errorf("results table missing success row: %q", view)
	}
	if !strings.Contains(view, "a.zip") {
		t.Errorf("results table missing saved file name: %q", view)
	}
	if !strings.Contains(view, "✗ FAILED") {
		t.Errorf("results table missing failed row: %q", view)
	}
}

// TestUpdateDownloadFinished transitions to the done screen.
func TestUpdateDownloadFinished(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenDownload
	m.cancelling = true

	mm, cmd := m.Update(downloadFinishedMsg{
		results: []download.Result{},
		err:     nil,
	})
	if cmd != nil {
		t.Errorf("Update(downloadFinishedMsg) cmd = %v, want nil", cmd)
	}
	updated := mm.(model)
	if updated.screen != screenDone {
		t.Errorf("screen = %d, want screenDone", updated.screen)
	}
	if updated.cancelling {
		t.Error("cancelling should be reset after download finishes")
	}
}

// TestSpinnerTickKeepsAnimating verifies spinner ticks keep the animation loop
// alive.
func TestSpinnerTickKeepsAnimating(t *testing.T) {
	m := newTestModel(t)
	msg := m.spinner.Tick()
	for i := 0; i < 20; i++ {
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		if cmd == nil {
			t.Fatalf("spinner stopped animating at tick %d", i)
		}
		next := cmd()
		nextMsg, ok := next.(spinner.TickMsg)
		if !ok {
			t.Fatalf("cmd returned %T, want spinner.TickMsg", next)
		}
		msg = nextMsg
	}
}

// waitCmd executes a tea.Cmd to obtain the next message.
func waitCmd(c tea.Cmd) tea.Msg {
	return c()
}

// TestFormatBytes covers the byte formatter edge cases.
func TestFormatBytes(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1.0 KB"},
		{1536, "1.5 KB"},
		{1048576, "1.0 MB"},
		{3221225472, "3.0 GB"},
	}
	for _, c := range cases {
		if got := formatBytes(c.in); got != c.want {
			t.Errorf("formatBytes(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestPercentOf covers percentage computation.
func TestPercentOf(t *testing.T) {
	if got := percentOf(50, 100); got != 0.5 {
		t.Errorf("percentOf(50,100) = %v, want 0.5", got)
	}
	if got := percentOf(0, 100); got != 0 {
		t.Errorf("percentOf(0,100) = %v, want 0", got)
	}
	if got := percentOf(10, 0); got != 0 {
		t.Errorf("percentOf(10,0) = %v, want 0", got)
	}
}

// TestComponentIDs preserves order.
func TestComponentIDs(t *testing.T) {
	components := []entity.Component{{ID: "b"}, {ID: "a"}, {ID: "c"}}
	got := componentIDs(components)
	want := []string{"b", "a", "c"}
	if len(got) != len(want) {
		t.Fatalf("componentIDs len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("componentIDs[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// TestBytesStatus covers status line formatting.
func TestBytesStatus(t *testing.T) {
	if got := bytesStatus(1024, 2048); got != "1.0 KB / 2.0 KB" {
		t.Errorf("bytesStatus = %q", got)
	}
	if got := bytesStatus(1024, 0); got != "1.0 KB" {
		t.Errorf("bytesStatus unknown total = %q", got)
	}
}

// TestSelectionViewLayout ensures the table renders the right header and rows.
func TestSelectionViewLayout(t *testing.T) {
	m := newTestModel(t)
	view := m.selectionView()

	if !strings.Contains(view, "Component") {
		t.Errorf("selection view missing table header")
	}
	if !strings.Contains(view, "ReHLDS") {
		t.Errorf("selection view missing component names")
	}
	if !strings.Contains(view, m.outputPath) {
		t.Errorf("selection view missing output path")
	}
	if !strings.Contains(view, "move up") {
		t.Errorf("selection view missing help footer")
	}
	// one line per component
	for i := 1; i < len(m.components); i++ {
		if !strings.Contains(view, m.components[i].Name) {
			t.Errorf("selection view missing %s", m.components[i].Name)
		}
	}
}

// TestDownloadViewRenders ensures the download screen renders bars and status.
func TestDownloadViewRenders(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenDownload
	m.overall = newProgressModel(m.progressBarWidth())
	m.downloads = map[string]*componentProgress{
		"rehlds": {
			progress:   newProgressModel(m.progressBarWidth()),
			status:     "1.0 KB / 2.0 KB",
			downloaded: 1024,
			total:      2048,
			speed:      512000,
			lastAt:     time.Now(),
			lastBytes:  0,
		},
	}
	m.order = []string{"rehlds"}

	view := m.downloadView()
	if !strings.Contains(view, "complete") {
		t.Errorf("download view missing completion counter")
	}
	if !strings.Contains(view, "ReHLDS") {
		t.Errorf("download view missing component name")
	}
	if !strings.Contains(view, "1.0 KB / 2.0 KB") {
		t.Errorf("download view missing byte status")
	}
	if !strings.Contains(view, "/s") {
		t.Errorf("download view missing speed")
	}
}
