package download

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/progress"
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
	viewport := shared.Rect{Width: 100, Height: 30}
	m := New(context.Background(), a.Download, components, nil, shared.EffectiveTargetOS(), viewport, a.DefaultOutPath(), nil)
	m.viewport = viewport
	return m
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

// TestDownloadsDoneCount verifies the aggregate completion counter.
func TestDownloadsDoneCount(t *testing.T) {
	m := newTestModel(t)
	m.downloads = map[string]componentProgress{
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
	m.downloads = map[string]componentProgress{
		"a": {progress: newProgressModel(40)},
		"b": {progress: newProgressModel(40)},
	}
	a := m.downloads["a"]
	a.progress = settleProgress(a.progress, 1.0)
	m.downloads["a"] = a
	b := m.downloads["b"]
	b.progress = settleProgress(b.progress, 0.5)
	m.downloads["b"] = b

	if got := m.overallPercent(); got != 0.75 {
		t.Errorf("overallPercent = %v, want 0.75", got)
	}
}

// TestUpdateProgressReArmsChannelRead verifies that handling a progress message
// re-arms drainDownloadCmd, so the download channel keeps being drained instead
// of filling up and stalling the run.
func TestUpdateProgressReArmsChannelRead(t *testing.T) {
	m := newTestModel(t)
	m.downloadCh = make(chan tea.Msg, 8)
	m.downloads = map[string]componentProgress{
		"rehlds": {progress: newProgressModel(40)},
	}
	m.order = []string{"rehlds"}
	m.overall = newProgressModel(40)

	mm, cmd := m.updateProgress(progressMsg{componentID: "rehlds", percent: 0.5, downloaded: 100, total: 200})
	m = mm.(Model)

	// Queue a message before running the batch: if drainDownloadCmd is re-armed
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

// TestComponentTableDownloadStatus verifies the download rows render the
// progress bar, percentage and speed, and a release tag when available.
func TestComponentTableDownloadStatus(t *testing.T) {
	m := newTestModel(t)
	m.viewport = shared.Rect{Width: 100, Height: 30}
	m.releases = map[string]entity.Release{m.components[0].ID: {TagName: "3.13.0.779"}}
	m.order = []string{m.components[0].ID}
	cp := m.downloads[m.components[0].ID]
	cp.progress = settleProgress(cp.progress, 1.0)
	cp.total = 100
	cp.downloaded = 100
	m.downloads[m.components[0].ID] = cp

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

// TestDownloadViewRenders ensures the download screen renders the table with
// a progress bar and speed for every component.
func TestDownloadViewRenders(t *testing.T) {
	m := newTestModel(t)
	m.viewport = shared.Rect{Width: 100, Height: 30}
	m.overall = newProgressModel(shared.ProgressBarWidth(100))
	m.downloads = map[string]componentProgress{
		"rehlds": {
			progress:   newProgressModel(shared.StatusBarWidth(100)),
			downloaded: 1024,
			total:      2048,
			speed:      512000,
			lastAt:     time.Now(),
			lastBytes:  0,
		},
	}
	m.order = []string{"rehlds"}
	cp := m.downloads["rehlds"]
	cp.progress = settleProgress(cp.progress, 0.5)
	m.downloads["rehlds"] = cp

	view := m.View()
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

// TestCancelRequested verifies q on the download screen cancels the context
// and shows the cancelling state.
func TestCancelRequested(t *testing.T) {
	m := newTestModel(t)

	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd != nil {
		t.Errorf("Update(q) cmd = %v, want nil", cmd)
	}
	updated := mm.(Model)
	if !updated.cancelling {
		t.Error("cancelling should be true after q")
	}
}

// TestDownloadViewScrollHint verifies a small content window turns the list
// scrollable and shows a hint pointing at hidden rows.
func TestDownloadViewScrollHint(t *testing.T) {
	m := newTestModel(t)
	// Force a table with more rows than the window can show: use the full
	// component list as the tracked rows.
	m.order = make([]string, 0, len(m.components))
	m.downloads = make(map[string]componentProgress, len(m.components))
	m.releases = make(map[string]entity.Release, len(m.components))
	for i, c := range m.components {
		m.order = append(m.order, c.ID)
		m.downloads[c.ID] = componentProgress{progress: newProgressModel(shared.StatusBarWidth(100))}
		m.releases[c.ID] = entity.Release{TagName: fmt.Sprintf("%d.0.0", i)}
	}

	mm, _ := m.Update(shared.ViewportMsg{
		Viewport: shared.Rect{Width: 100, Height: 6},
		Content:  shared.Rect{Width: 100, Height: 6},
	})
	m = mm.(Model)

	view := m.View()
	if !strings.Contains(view, "below") {
		t.Errorf("download view with a small window missing scroll hint: %q", view)
	}
	if !strings.Contains(view, m.components[0].Name) {
		t.Errorf("download view should show the first component: %q", view)
	}
}

// TestDownloadScrollRevealsRows verifies pressing down moves the window so
// later rows become visible.
func TestDownloadScrollRevealsRows(t *testing.T) {
	m := newTestModel(t)
	m.order = make([]string, 0, len(m.components))
	m.downloads = make(map[string]componentProgress, len(m.components))
	for _, c := range m.components {
		m.order = append(m.order, c.ID)
		m.downloads[c.ID] = componentProgress{progress: newProgressModel(shared.StatusBarWidth(100))}
	}
	mm, _ := m.Update(shared.ViewportMsg{
		Viewport: shared.Rect{Width: 100, Height: 6},
		Content:  shared.Rect{Width: 100, Height: 6},
	})
	m = mm.(Model)

	// Scroll to the bottom.
	last := m.components[len(m.components)-1]
	for i := 0; i < len(m.components); i++ {
		mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
		m = mm.(Model)
	}

	view := m.View()
	if !strings.Contains(view, last.Name) {
		t.Errorf("after scrolling down the download view should show the last component: %q", view)
	}
}
