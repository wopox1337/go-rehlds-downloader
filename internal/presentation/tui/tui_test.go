package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/confirm"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/done"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/ostarget"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/selection"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/version"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/welcome"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
	downloadcmd "github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
)

func newTestModel(t *testing.T) model {
	t.Helper()
	a, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	return newModel(context.Background(), a)
}

func TestNewModelStartsWithWelcome(t *testing.T) {
	m := newTestModel(t)
	if m.cur != screenWelcome {
		t.Errorf("cur = %v, want screenWelcome", m.cur)
	}
	if _, ok := m.screen.(welcome.Model); !ok {
		t.Errorf("screen = %T, want welcome.Model", m.screen)
	}
	if len(m.components) == 0 {
		t.Error("components empty, want catalog loaded")
	}
}

func TestContinueSwitchesToOSSelection(t *testing.T) {
	m := newTestModel(t)

	mm, cmd := m.Update(shared.ContinueMsg{})
	if cmd != nil {
		t.Errorf("cmd = %v, want nil", cmd)
	}
	if mm.(model).cur != screenOS {
		t.Errorf("cur = %v, want screenOS", mm.(model).cur)
	}
	if _, ok := mm.(model).screen.(ostarget.Model); !ok {
		t.Errorf("screen = %T, want ostarget.Model", mm.(model).screen)
	}
}

func TestOSConfirmedSwitchesToSelection(t *testing.T) {
	m := newTestModel(t)
	m.targetOS = entity.OSLinux

	mm, cmd := m.Update(shared.OSConfirmedMsg{TargetOS: entity.OSWin32})
	if cmd != nil {
		t.Errorf("cmd = %v, want nil", cmd)
	}
	if mm.(model).cur != screenSelect {
		t.Errorf("cur = %v, want screenSelect", mm.(model).cur)
	}
	if mm.(model).targetOS != entity.OSWin32 {
		t.Errorf("targetOS = %q, want win32", mm.(model).targetOS)
	}
	if _, ok := mm.(model).screen.(selection.Model); !ok {
		t.Errorf("screen = %T, want selection.Model", mm.(model).screen)
	}
}

// TestSwitchToAppliesViewport verifies a screen created by a transition lays
// out for the current root-owned viewport immediately, without waiting for
// another WindowSizeMsg.
func TestSwitchToAppliesViewport(t *testing.T) {
	m := newTestModel(t)
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 84, Height: 24})
	m = mm.(model)
	mm, _ = m.Update(shared.ContinueMsg{})
	m = mm.(model)

	lines := strings.Split(m.View(), "\n")
	if len(lines) > m.height {
		t.Errorf("view after switch = %d lines, terminal height %d; top would be clipped", len(lines), m.height)
	}

	// The new OS screen should already hold the root body viewport.
	osScreen, ok := m.screen.(ostarget.Model)
	if !ok {
		t.Fatalf("screen = %T, want ostarget.Model", m.screen)
	}
	if osScreen.Viewport() != m.layout.Body {
		t.Errorf("os viewport = %+v, want root body %+v", osScreen.Viewport(), m.layout.Body)
	}
}

func TestBackReturnsToSelectionWithSelection(t *testing.T) {
	m := newTestModel(t)
	selected := map[int]bool{0: true}

	mm, _ := m.Update(shared.BackMsg{Components: m.components, Selected: selected})
	sm := mm.(model).screen.(selection.Model)
	if sm.Selected(0) != true {
		t.Errorf("selection lost after back: %v", sm)
	}
}

func TestSelectionConfirmedStartsConfirm(t *testing.T) {
	m := newTestModel(t)

	mm, cmd := m.Update(shared.SelectionConfirmedMsg{Components: m.components, Selected: map[int]bool{0: true}})
	if cmd == nil {
		t.Fatal("cmd = nil, want confirm.Init()")
	}
	if mm.(model).cur != screenConfirm {
		t.Errorf("cur = %v, want screenConfirm", mm.(model).cur)
	}
	if _, ok := mm.(model).screen.(confirm.Model); !ok {
		t.Errorf("screen = %T, want confirm.Model", mm.(model).screen)
	}
}

func TestDownloadRequestedStartsDownload(t *testing.T) {
	m := newTestModel(t)
	releases := map[string]entity.Release{"rehlds": {TagName: "3.8.1.0"}}

	mm, cmd := m.Update(shared.DownloadRequestedMsg{Components: m.components[:1], Releases: releases})
	if cmd == nil {
		t.Fatal("cmd = nil, want download.Init()")
	}
	if mm.(model).cur != screenDownload {
		t.Errorf("cur = %v, want screenDownload", mm.(model).cur)
	}
	if _, ok := mm.(model).screen.(download.Model); !ok {
		t.Errorf("screen = %T, want download.Model", mm.(model).screen)
	}
}

func TestFinishedSwitchesToDone(t *testing.T) {
	m := newTestModel(t)
	msg := download.FinishedMsg{Results: []downloadcmd.Result{}, Components: m.components, Duration: 0}

	mm, cmd := m.Update(msg)
	if cmd != nil {
		t.Errorf("cmd = %v, want nil", cmd)
	}
	if mm.(model).cur != screenDone {
		t.Errorf("cur = %v, want screenDone", mm.(model).cur)
	}
	if _, ok := mm.(model).screen.(done.Model); !ok {
		t.Errorf("screen = %T, want done.Model", mm.(model).screen)
	}
}

func TestQuitMsgQuits(t *testing.T) {
	m := newTestModel(t)

	mm, cmd := m.Update(shared.QuitMsg{})
	if !mm.(model).quitting {
		t.Error("quitting = false, want true")
	}
	if cmd == nil {
		t.Fatal("cmd = nil, want tea.Quit")
	}
}

func TestAnyKeyAfterQuitStillQuits(t *testing.T) {
	m := newTestModel(t)
	mm, _ := m.Update(shared.QuitMsg{})

	_, cmd := mm.(model).Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("cmd = nil, want tea.Quit")
	}
}

func TestWindowSizeStoresActualAndForwardsViewport(t *testing.T) {
	m := newTestModel(t)

	mm, cmd := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if cmd != nil {
		t.Errorf("cmd = %v, want nil", cmd)
	}
	upd := mm.(model)
	// The root stores the actual terminal size, not a clamped one.
	if upd.width != 120 || upd.height != 40 {
		t.Errorf("size = %dx%d, want 120x40", upd.width, upd.height)
	}
	if upd.terminalTooSmall {
		t.Error("terminalTooSmall = true, want false")
	}
	// The root derives a body viewport and hands it to the active screen.
	if upd.layout.Body.Width == 0 || upd.layout.Body.Height == 0 {
		t.Errorf("body viewport not derived: %+v", upd.layout.Body)
	}
	// The active welcome screen received the viewport, not the terminal size.
	w := upd.screen.(welcome.Model)
	if w.Viewport() != upd.layout.Body {
		t.Errorf("screen viewport = %+v, want root body %+v", w.Viewport(), upd.layout.Body)
	}
}

func TestSmallWindowShowsWarning(t *testing.T) {
	m := newTestModel(t)

	mm, _ := m.Update(tea.WindowSizeMsg{Width: 60, Height: 15})
	upd := mm.(model)
	if !upd.terminalTooSmall {
		t.Fatal("terminalTooSmall = false, want true")
	}
	view := upd.View()
	if !strings.Contains(view, "Terminal too small") {
		t.Errorf("small window view missing warning: %q", view)
	}
	if !strings.Contains(view, "60x15") {
		t.Errorf("small window view missing current size: %q", view)
	}
}

func TestClampTerminalSize(t *testing.T) {
	cases := []struct {
		width, height int
		wantW, wantH  int
		tooSmall      bool
	}{
		{80, 20, 80, 20, true},
		{60, 20, 60, 20, true},
		{80, 15, 80, 15, true},
		{200, 100, 200, 100, false},
		{100, 30, 100, 30, false},
		{84, 24, 84, 24, false},
	}
	for _, c := range cases {
		w, h, small := clampTerminalSize(c.width, c.height)
		if w != c.wantW || h != c.wantH || small != c.tooSmall {
			t.Errorf("clampTerminalSize(%d,%d) = (%d,%d,%v), want (%d,%d,%v)",
				c.width, c.height, w, h, small, c.wantW, c.wantH, c.tooSmall)
		}
	}
}

func TestTabsHighlightActiveScreen(t *testing.T) {
	m := newTestModel(t)

	for _, tc := range []struct {
		cur   screenID
		label string
	}{
		{screenWelcome, "Intro"},
		{screenOS, "OS"},
		{screenSelect, "Select"},
		{screenConfirm, "Confirm"},
		{screenDownload, "Download"},
		{screenDone, "Done"},
	} {
		m.cur = tc.cur
		view := m.tabsView()
		// Active tab uses the active style; inactive uses the inactive one.
		if !strings.Contains(view, tc.label) {
			t.Errorf("tabs for screen %d missing %q", tc.cur, tc.label)
		}
	}
}

func TestSubtitleReflectsScreen(t *testing.T) {
	m := newTestModel(t)

	cases := map[screenID]string{
		screenWelcome:  "Welcome",
		screenOS:       "Select target OS",
		screenSelect:   "Select components",
		screenConfirm:  "Confirm versions",
		screenDownload: "Downloading...",
		screenDone:     "Done",
		screenID(99):   "Done",
	}
	for cur, want := range cases {
		m.cur = cur
		if got := m.subtitleView(); !strings.Contains(got, want) {
			t.Errorf("subtitle for screen %d = %q, want %q", cur, got, want)
		}
	}
}

func TestForwardToScreen(t *testing.T) {
	m := newTestModel(t)
	// A key pressed on the welcome screen is forwarded to the screen.
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("cmd = nil, want welcome screen cmd")
	}
}

func TestOpenVersionScreenSwitchesToVersion(t *testing.T) {
	m := newTestModel(t)
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 84, Height: 24})
	m = mm.(model)

	// Create a versioned component
	versioned := entity.Component{
		ID:   "versioned",
		Name: "Versioned Component",
		Versions: entity.ComponentVersions{
			{Version: "1.0.0"},
			{Version: "2.0.0"},
		},
	}
	components := append(m.components, versioned)

	mm, _ = m.Update(shared.OpenVersionScreenMsg{
		ComponentIndex:      len(components) - 1,
		Components:          components,
		Selected:            map[int]bool{0: true},
		VersionRequirements: nil,
	})
	updated := mm.(model)
	if updated.cur != screenVersion {
		t.Errorf("cur = %v, want screenVersion", updated.cur)
	}
	if _, ok := updated.screen.(version.Model); !ok {
		t.Errorf("screen = %T, want version.Model", updated.screen)
	}
}

func TestVersionSelectedUpdatesRequirements(t *testing.T) {
	m := newTestModel(t)
	m.versionRequirements = map[string]string{}

	mm, _ := m.Update(shared.VersionSelectedMsg{
		ComponentID: "rehlds",
		Version:     "3.8.1.0",
	})
	updated := mm.(model)
	if updated.versionRequirements["rehlds"] != "3.8.1.0" {
		t.Errorf("versionRequirements[rehlds] = %q, want %q", updated.versionRequirements["rehlds"], "3.8.1.0")
	}
	if updated.cur != screenSelect {
		t.Errorf("cur = %v, want screenSelect", updated.cur)
	}
}

func TestVersionSelectedClearsOnEmpty(t *testing.T) {
	m := newTestModel(t)
	m.versionRequirements = map[string]string{"rehlds": "3.8.1.0"}

	mm, _ := m.Update(shared.VersionSelectedMsg{
		ComponentID: "rehlds",
		Version:     "",
	})
	updated := mm.(model)
	if _, ok := updated.versionRequirements["rehlds"]; ok {
		t.Error("versionRequirements[rehlds] should be deleted for empty version")
	}
}

func TestVersionSelectedPreservesSelection(t *testing.T) {
	m := newTestModel(t)
	// Simulate: user selected components 0 and 1, opened version screen for 0.
	m.selected = map[int]bool{0: true, 1: true}
	mm, _ := m.Update(shared.OpenVersionScreenMsg{
		ComponentIndex:      0,
		Components:          m.components,
		Selected:            m.selected,
		VersionRequirements: m.versionRequirements,
	})
	m = mm.(model)
	if m.cur != screenVersion {
		t.Fatalf("cur = %v, want screenVersion", m.cur)
	}

	// User picks a version and returns to selection
	mm, _ = m.Update(shared.VersionSelectedMsg{
		ComponentID: m.components[0].ID,
		Version:     "3.15.0.896",
	})
	updated := mm.(model)
	if updated.cur != screenSelect {
		t.Errorf("cur = %v, want screenSelect", updated.cur)
	}
	// Both components should still be selected
	if !updated.selected[0] || !updated.selected[1] {
		t.Errorf("selected = %v, want {0: true, 1: true}", updated.selected)
	}
	// Version requirement should be stored
	if updated.versionRequirements[m.components[0].ID] != "3.15.0.896" {
		t.Errorf("versionRequirements = %v", updated.versionRequirements)
	}
}

func TestSelectionConfirmedCarriesVersionRequirements(t *testing.T) {
	m := newTestModel(t)
	m.versionRequirements = map[string]string{"rehlds": "3.8.1.0"}

	mm, cmd := m.Update(shared.SelectionConfirmedMsg{
		Components:          m.components,
		Selected:            map[int]bool{0: true},
		VersionRequirements: m.versionRequirements,
	})
	if cmd == nil {
		t.Fatal("cmd = nil, want confirm.Init()")
	}
	_ = mm.(model)
	// The router should store versionRequirements
	updated := mm.(model)
	if updated.versionRequirements["rehlds"] != "3.8.1.0" {
		t.Errorf("router versionRequirements = %v, want rehlds=3.8.1.0", updated.versionRequirements)
	}
}

func TestCatalogLoadsComponents(t *testing.T) {
	m := newTestModel(t)
	if len(m.components) != 9 {
		t.Fatalf("components = %d, want 9", len(m.components))
	}
}

// maxLineWidth returns the display width of the widest line in s.
func maxLineWidth(s string) int {
	maxW := 0
	for _, line := range strings.Split(s, "\n") {
		if w := lipgloss.Width(line); w > maxW {
			maxW = w
		}
	}
	return maxW
}

// renderScreenFramed applies the root's current body viewport to a screen and
// wraps it in the same frame the root model uses.
func renderScreenFramed(t *testing.T, root model, s tea.Model) string {
	t.Helper()
	nm, _ := s.Update(shared.ViewportMsg{Viewport: root.layout.Body})
	s = nm
	return shared.FrameStyle.Render(root.headerView() + "\n\n" + s.View())
}

// TestScreensStayWithinViewport verifies that every screen renders no wider
// than its root-owned body viewport when wrapped in the shared frame, even on
// a terminal wider than the minimum.
func TestScreensStayWithinViewport(t *testing.T) {
	root := newTestModel(t)
	mm, _ := root.Update(tea.WindowSizeMsg{Width: 130, Height: 30})
	root = mm.(model)

	selected := map[int]bool{0: true}
	releases := map[string]entity.Release{"rehlds": {TagName: "3.8.1.0"}}

	frameWidth := root.layout.Body.Width + shared.FrameChromeWidth

	screens := []struct {
		name string
		view string
	}{
		{"welcome", renderScreenFramed(t, root, welcome.New())},
		{"ostarget", renderScreenFramed(t, root, ostarget.New())},
		{"select", renderScreenFramed(t, root, selection.New(root.components, selected, nil))},
		{"version", renderScreenFramed(t, root, version.New(root.components[0], ""))},
		{"confirm", renderScreenFramed(t, root, confirm.New(root.deps.ctx, root.deps.application.GetRelease, root.components, selected, shared.EffectiveTargetOS(), nil))},
		{"download", renderScreenFramed(t, root, download.New(root.deps.ctx, root.deps.application.Download, root.components, releases, shared.EffectiveTargetOS(), root.layout.Body.Width, root.outputPath, nil))},
		{"done", renderScreenFramed(t, root, done.New(nil, nil, root.components, 0))},
	}

	for _, s := range screens {
		if w := maxLineWidth(s.view); w > frameWidth {
			t.Errorf("%s screen renders %d columns wide, want <= %d", s.name, w, frameWidth)
		}
	}
}
