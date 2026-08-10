package tui

import (
	"context"
	"fmt"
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
	a, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	m := newModel(context.Background(), a)
	m.screen = screenSelect
	m.width = 100
	m.height = 30
	m.help.Width = 100
	m.table.SetWidth(tableWidth(100))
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

// settleProgress drives the spring animation of a progress model until it
// reaches equilibrium at the given target, returning the settled model.
func settleProgress(p progress.Model, target float64) progress.Model {
	cmd := p.SetPercent(target)
	for i := 0; i < 2000 && cmd != nil; i++ {
		msg := cmd()
		fm, ok := msg.(progress.FrameMsg)
		if !ok {
			break
		}
		np, next := p.Update(fm)
		p = np.(progress.Model)
		cmd = next
	}
	return p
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

	view := m.resultsTable()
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
	m.lastComponents = []entity.Component{m.components[0], m.components[1], m.components[2]}
	m.results = []download.Result{
		{Component: m.components[0], Release: entity.Release{TagName: "1.2.3"}, SavedPath: "./rehlds_output/a.zip"},
		{Component: m.components[1], Err: fmt.Errorf("ReAPI: context canceled")},
	}

	view := m.resultsTable()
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
	m.lastComponents = []entity.Component{m.components[0], m.components[1], m.components[2]}
	m.results = []download.Result{
		{Component: m.components[0], Release: entity.Release{TagName: "1.2.3"}, SavedPath: "./rehlds_output/a.zip"},
		{Component: m.components[1], Err: fmt.Errorf("ReGameDLL: context canceled")},
	}

	view := m.resultsTable()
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

// TestUpdateDownloadFinished transitions to the done screen on a normal finish.
func TestUpdateDownloadFinished(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenDownload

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

// TestUpdateDownloadFinishedCancelled shows the done screen after a cancelled
// run so the user can see per-component status instead of exiting immediately.
func TestUpdateDownloadFinishedCancelled(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenDownload
	m.cancelling = true

	mm, cmd := m.Update(downloadFinishedMsg{
		results: []download.Result{{Err: context.Canceled}},
		err:     context.Canceled,
	})
	if cmd != nil {
		t.Errorf("Update(downloadFinishedMsg) cmd = %v, want nil", cmd)
	}
	updated := mm.(model)
	if updated.screen != screenDone {
		t.Errorf("screen = %d, want screenDone", updated.screen)
	}
	if updated.quitting {
		t.Error("quitting should not be set; the done screen must show the summary")
	}
	if updated.cancelling {
		t.Error("cancelling should be reset after download finishes")
	}
}

// TestUpdateProgressReArmsChannelRead verifies that handling a progress message
// re-arms waitDownloadMsg, so the download channel keeps being drained instead
// of filling up and stalling the run.
func TestUpdateProgressReArmsChannelRead(t *testing.T) {
	m := newTestModel(t)
	m.downloadCh = make(chan tea.Msg, 8)
	m.downloads = map[string]*componentProgress{
		"rehlds": {progress: newProgressModel(40)},
	}
	m.order = []string{"rehlds"}
	m.overall = newProgressModel(40)

	mm, cmd := m.updateProgress(progressMsg{componentID: "rehlds", percent: 0.5, downloaded: 100, total: 200})
	m = mm.(model)

	// Queue a message before running the batch: if waitDownloadMsg is re-armed
	// it consumes it; if not, the batch only contains the progress commands.
	m.downloadCh <- progressMsg{componentID: "rehlds", percent: 0.6, downloaded: 120, total: 200}

	batchMsg, ok := cmd().(tea.BatchMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want tea.BatchMsg", cmd())
	}
	for _, c := range batchMsg {
		if msg := c(); msg != nil {
			if _, ok := msg.(progressMsg); ok {
				return // channel read was re-armed
			}
		}
	}
	t.Errorf("batch %v did not contain the queued progressMsg: channel not drained", batchMsg)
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

// TestConfirmViewRenders ensures the confirmation step lists the selected
// components and the output directory.
func TestConfirmViewRenders(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenConfirm
	m.selected[0] = true
	m.selected[2] = true
	m.outputPath = "./server"

	view := m.confirmView()
	if !strings.Contains(view, m.components[0].Name) {
		t.Errorf("confirm view missing %s", m.components[0].Name)
	}
	if !strings.Contains(view, m.components[2].Name) {
		t.Errorf("confirm view missing %s", m.components[2].Name)
	}
	if strings.Contains(view, m.outputPath) {
		t.Errorf("confirm view should not show the output path %q", m.outputPath)
	}
	if !strings.Contains(view, "Confirm") {
		t.Errorf("confirm view missing tab bar")
	}
}

// TestConfirmViewShowsVersions ensures the confirm screen lists the resolved
// version tags so the user can verify what will be downloaded.
func TestConfirmViewShowsVersions(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenConfirm
	m.selected[0] = true
	m.selected[2] = true
	m.releases = map[string]entity.Release{
		m.components[0].ID: {TagName: "3.13.0.779"},
		m.components[2].ID: {TagName: "5.30.0.700"},
	}

	view := m.confirmView()
	if !strings.Contains(view, "3.13.0.779") {
		t.Errorf("confirm view missing release tag for %s", m.components[0].ID)
	}
	if !strings.Contains(view, "5.30.0.700") {
		t.Errorf("confirm view missing release tag for %s", m.components[2].ID)
	}
}

// TestConfirmViewResolving ensures the confirm screen announces version
// resolution and does not hint at starting the download yet.
func TestConfirmViewResolving(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenConfirm
	m.resolving = true
	m.selected[0] = true

	view := m.confirmView()
	if !strings.Contains(view, "Resolving latest versions") {
		t.Errorf("confirm view missing resolution hint: %q", view)
	}
}

// TestConfirmViewResolutionError ensures a resolution failure is shown and the
// download stays blocked.
func TestConfirmViewResolutionError(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenConfirm
	m.resolveErr = fmt.Errorf("rate limited")
	m.selected[0] = true

	view := m.confirmView()
	if !strings.Contains(view, "rate limited") {
		t.Errorf("confirm view missing resolution error: %q", view)
	}
	if m.canDownload() {
		t.Error("canDownload should be false after a resolution error")
	}
}

// TestCanDownload gates the start of a download on a successful resolution.
func TestCanDownload(t *testing.T) {
	m := newTestModel(t)
	m.selected[0] = true

	if m.canDownload() {
		t.Error("canDownload should be false before any resolution")
	}
	m.resolving = true
	if m.canDownload() {
		t.Error("canDownload should be false while resolving")
	}
	m.resolving = false
	m.releases = map[string]entity.Release{m.components[0].ID: {TagName: "1.0.0"}}
	if !m.canDownload() {
		t.Error("canDownload should be true after a successful resolution")
	}
	m.resolveErr = fmt.Errorf("boom")
	if m.canDownload() {
		t.Error("canDownload should be false after a resolution error")
	}
}

// TestConfirmStartBlockedWhileResolving verifies enter on the confirm screen
// does not start a download until the versions are resolved.
func TestConfirmStartBlockedWhileResolving(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenConfirm
	m.resolving = true
	m.selected[0] = true

	mm, _ := m.updateKey(tea.KeyMsg{Type: tea.KeyEnter})
	updated := mm.(model)
	if updated.screen != screenConfirm {
		t.Errorf("screen = %d, want screenConfirm while resolving", updated.screen)
	}
}

// TestMouseClickToggles verifies a left click on the selection table toggles
// the hovered row using terminal Y coordinates.
func TestMouseClickToggles(t *testing.T) {
	m := newTestModel(t)
	row := 1
	y := m.selectionTableTop() + 2 + row

	mm, _ := m.updateMouse(tea.MouseEvent{Type: tea.MouseLeft, Action: tea.MouseActionPress, X: 5, Y: y})
	updated := mm.(model)

	if !updated.selected[row] {
		t.Errorf("row %d not selected after click", row)
	}
}

// TestMouseWheelScrolls verifies wheel events move the table cursor.
func TestMouseWheelScrolls(t *testing.T) {
	m := newTestModel(t)
	m.table.SetCursor(3)

	mm, _ := m.updateMouse(tea.MouseEvent{Type: tea.MouseWheelDown})
	updated := mm.(model)
	if updated.table.Cursor() != 4 {
		t.Errorf("cursor after wheel down = %d, want 4", updated.table.Cursor())
	}

	mm, _ = updated.updateMouse(tea.MouseEvent{Type: tea.MouseWheelUp})
	updated = mm.(model)
	if updated.table.Cursor() != 3 {
		t.Errorf("cursor after wheel up = %d, want 3", updated.table.Cursor())
	}
}

// TestTabsViewHighlightsCurrent verifies the active step is highlighted.
func TestTabsViewHighlightsCurrent(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenConfirm
	view := m.tabsView()
	// The active tab gets a background color.
	if !strings.Contains(view, "2 · Confirm") {
		t.Errorf("tabs view missing current step: %q", view)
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

func TestWindowSizeClampsToReasonableBounds(t *testing.T) {
	m := newTestModel(t)

	updated, cmd := m.Update(tea.WindowSizeMsg{Width: 200, Height: 80})
	if cmd != nil {
		t.Fatalf("Update(WindowSizeMsg) cmd = %v, want nil", cmd)
	}

	got := updated.(model)
	if got.width != maxTerminalWidth {
		t.Errorf("width = %d, want %d", got.width, maxTerminalWidth)
	}
	if got.height != maxTerminalHeight {
		t.Errorf("height = %d, want %d", got.height, maxTerminalHeight)
	}
}

func TestViewShowsResizeHintForSmallTerminal(t *testing.T) {
	m := newTestModel(t)
	m.width = 70
	m.height = 16
	m.terminalTooSmall = true

	view := m.View()
	if !strings.Contains(view, "Please resize") {
		t.Fatalf("view missing resize hint: %q", view)
	}
	if !strings.Contains(view, "80x20") {
		t.Fatalf("view missing minimum size hint: %q", view)
	}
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

// TestComponentTableRows verifies the shared table lists the selected
// components with their release on the confirm screen.
func TestComponentTableRows(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenConfirm
	m.selected[0] = true
	m.selected[2] = true
	m.releases = map[string]entity.Release{
		m.components[0].ID: {TagName: "3.13.0.779"},
		m.components[2].ID: {TagName: "5.30.0.700"},
	}

	rows := m.componentRows()
	if len(rows) != 2 {
		t.Fatalf("componentRows len = %d, want 2", len(rows))
	}
	if rows[0][0] != m.components[0].Name {
		t.Errorf("rows[0] component = %q, want %q", rows[0][0], m.components[0].Name)
	}
	if rows[0][1] != "3.13.0.779" {
		t.Errorf("rows[0] release = %q, want %q", rows[0][1], "3.13.0.779")
	}
	if !strings.Contains(rows[0][2], "Ready") {
		t.Errorf("rows[0] status = %q, want a Ready marker", rows[0][2])
	}
	if rows[1][1] != "5.30.0.700" {
		t.Errorf("rows[1] release = %q, want %q", rows[1][1], "5.30.0.700")
	}

	// While resolving the status cell carries the spinner.
	m.resolving = true
	rows = m.componentRows()
	if !strings.Contains(rows[0][2], "Resolving") {
		t.Errorf("resolving status = %q, want a Resolving marker", rows[0][2])
	}
}

// TestComponentTableDownloadStatus verifies the download rows render the
// progress bar, percentage and speed, and a release tag when available.
func TestComponentTableDownloadStatus(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenDownload
	m.releases = map[string]entity.Release{m.components[0].ID: {TagName: "3.13.0.779"}}
	m.order = []string{m.components[0].ID}
	cp := &componentProgress{progress: newProgressModel(m.statusBarWidth()), total: 100, downloaded: 100}
	cp.progress = settleProgress(cp.progress, 1.0)
	m.downloads = map[string]*componentProgress{m.components[0].ID: cp}

	rows := m.componentRows()
	if len(rows) != 1 {
		t.Fatalf("componentRows len = %d, want 1", len(rows))
	}
	if rows[0][1] != "3.13.0.779" {
		t.Errorf("rows[0] release = %q, want %q", rows[0][1], "3.13.0.779")
	}
	if !strings.Contains(rows[0][2], "100%") {
		t.Errorf("rows[0] status = %q, want a percentage", rows[0][2])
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
	if strings.Contains(view, m.outputPath) {
		t.Errorf("selection view should not show the output path")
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

func TestWelcomeViewRendersIntro(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenWelcome

	view := m.View()
	if !strings.Contains(view, "What this tool does") {
		t.Fatalf("welcome view missing intro heading: %q", view)
	}
	if !strings.Contains(view, "Press Enter to get started") {
		t.Fatalf("welcome view missing start prompt: %q", view)
	}
	if !strings.Contains(view, "continue") {
		t.Fatalf("welcome view missing continue help label: %q", view)
	}
}

func TestWelcomeEnterAdvancesToSelection(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenWelcome

	mm, _ := m.updateKey(tea.KeyMsg{Type: tea.KeyEnter})
	updated := mm.(model)
	if updated.screen != screenSelect {
		t.Errorf("screen = %d, want screenSelect", updated.screen)
	}
}

// TestDownloadViewRenders ensures the download screen renders the table with
// a progress bar and speed for every component.
func TestDownloadViewRenders(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenDownload
	m.overall = newProgressModel(m.progressBarWidth())
	m.downloads = map[string]*componentProgress{
		"rehlds": {
			progress:   newProgressModel(m.statusBarWidth()),
			downloaded: 1024,
			total:      2048,
			speed:      512000,
			lastAt:     time.Now(),
			lastBytes:  0,
		},
	}
	m.order = []string{"rehlds"}
	m.downloads["rehlds"].progress = settleProgress(m.downloads["rehlds"].progress, 0.5)

	view := m.downloadView()
	if !strings.Contains(view, "complete") {
		t.Errorf("download view missing completion counter")
	}
	if !strings.Contains(view, "ReHLDS") {
		t.Errorf("download view missing component name")
	}
	if !strings.Contains(view, "50%") {
		t.Errorf("download view missing progress percentage")
	}
	if !strings.Contains(view, "/s") {
		t.Errorf("download view missing speed")
	}
	if !strings.Contains(view, "Press q/ctrl+c to cancel") {
		t.Errorf("download view missing cancel hint")
	}
}

// TestResultsTableFitsNarrowWidth verifies the "Saved to" column is not
// truncated on an 80-column terminal.
func TestResultsTableFitsNarrowWidth(t *testing.T) {
	m := newTestModel(t)
	m.width = 80
	m.lastComponents = []entity.Component{{ID: "rechecker", Name: "ReChecker"}}
	m.results = []download.Result{
		{
			Component: entity.Component{ID: "rechecker", Name: "ReChecker"},
			Release:   entity.Release{TagName: "3.8.1.0"},
			SavedPath: "./rehlds_output/rechecker_3.8.1.0.zip",
		},
	}

	view := m.resultsTable()
	if !strings.Contains(view, "Details") {
		t.Errorf("results table missing 'Details' header at width 80")
	}
	if !strings.Contains(view, "rechecker_3.8.1.0.zip") {
		t.Errorf("results table missing saved file name at width 80:\n%s", view)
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

// TestDoneViewAnyKeyExits verifies the done screen announces that any key exits.
func TestDoneViewAnyKeyExits(t *testing.T) {
	m := newTestModel(t)
	m.screen = screenDone
	view := m.doneView()
	if !strings.Contains(view, "any key to exit") {
		t.Errorf("done view missing exit hint: %q", view)
	}
}
