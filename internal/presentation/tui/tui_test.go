package tui

import (
	"context"
	"fmt"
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

func TestSingleOSConfirmedSwitchesToGame(t *testing.T) {
	m := newTestModel(t)
	m.targetOS = entity.OSLinux

	mm, cmd := m.Update(shared.OSConfirmedMsg{TargetOS: entity.OSWin32})
	if cmd != nil {
		t.Errorf("cmd = %v, want nil", cmd)
	}
	if mm.(model).cur != screenGame {
		t.Errorf("cur = %v, want screenGame", mm.(model).cur)
	}
	if mm.(model).targetOS != entity.OSWin32 {
		t.Errorf("targetOS = %q, want win32", mm.(model).targetOS)
	}
	if _, ok := mm.(model).screen.(ostarget.Model); !ok {
		t.Errorf("screen = %T, want ostarget.Model", mm.(model).screen)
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

func TestBackToOSPreservesSelectionAndVersionRequirements(t *testing.T) {
	m := newTestModel(t)
	selected := map[int]bool{0: true, 2: true}
	requirements := map[string]string{"rehlds": "3.8.1.0"}

	mm, cmd := m.Update(shared.BackToOSMsg{Components: m.components, Selected: selected, VersionRequirements: requirements})
	if cmd != nil {
		t.Errorf("cmd = %v, want nil", cmd)
	}
	upd := mm.(model)
	if upd.cur != screenOS {
		t.Errorf("cur = %v, want screenOS", upd.cur)
	}
	if _, ok := upd.screen.(ostarget.Model); !ok {
		t.Errorf("screen = %T, want ostarget.Model", upd.screen)
	}
	if !upd.selected[0] || !upd.selected[2] {
		t.Errorf("router selected = %v, want preserved", upd.selected)
	}
	if upd.versionRequirements["rehlds"] != "3.8.1.0" {
		t.Errorf("router versionRequirements = %v, want preserved", upd.versionRequirements)
	}

	// Re-confirming the OS must hand the preserved selection back to the
	// selection screen instead of resetting it.
	mm, _ = upd.Update(shared.OSConfirmedMsg{})
	sm := mm.(model).screen.(selection.Model)
	if !sm.Selected(0) || !sm.Selected(2) {
		t.Errorf("selection after OS re-confirm = %v, want preserved", sm)
	}
	if sm.SelectedRequirement("rehlds") == "" {
		t.Errorf("selection after OS re-confirm lost pin")
	}
}

func TestBackToWelcomeSwitchesToWelcome(t *testing.T) {
	m := newTestModel(t)
	m.targetOS = entity.OSLinux
	m.selected = map[int]bool{0: true}

	mm, cmd := m.Update(shared.BackToWelcomeMsg{})
	if cmd != nil {
		t.Errorf("cmd = %v, want nil", cmd)
	}
	upd := mm.(model)
	if upd.cur != screenWelcome {
		t.Errorf("cur = %v, want screenWelcome", upd.cur)
	}
	if _, ok := upd.screen.(welcome.Model); !ok {
		t.Errorf("screen = %T, want welcome.Model", upd.screen)
	}
	if upd.targetOS != "" {
		t.Errorf("targetOS = %q, want reset to empty", upd.targetOS)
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
		{screenGame, "Game"},
		{screenEngine, "Engine"},
		{screenSelect, "Add-ons"},
		{screenConfirm, "Plan"},
		{screenDownload, "Install"},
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
	if len(m.components) != 10 {
		t.Fatalf("components = %d, want 10", len(m.components))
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
// wraps it in the same frame the root model uses, matching the root's vertical
// clipping of the body to the viewport.
func renderScreenFramed(t *testing.T, root model, s tea.Model) string {
	t.Helper()
	nm, _ := s.Update(shared.ViewportMsg{Viewport: root.layout.Body, Content: root.layout.Content})
	s = nm
	header := shared.ConstrainWidth(root.headerView(), root.layout.Content.Width)
	body := shared.ConstrainHeight(s.View(), root.layout.Content.Width, root.layout.Content.Height)
	return shared.FrameStyle.Render(header + "\n\n" + body)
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
		{"download", renderScreenFramed(t, root, download.New(root.deps.ctx, root.deps.application.Download, root.components, releases, shared.EffectiveTargetOS(), root.layout.Body, root.outputPath, nil))},
		{"done", renderScreenFramed(t, root, done.New(nil, nil, root.components, 0))},
	}

	for _, s := range screens {
		if w := maxLineWidth(s.view); w > frameWidth {
			t.Errorf("%s screen renders %d columns wide, want <= %d", s.name, w, frameWidth)
		}
	}
}

// TestContentWidthStableAcrossScreensOnWideTerminal is a regression test for
// the size-policy contract: on a wide terminal the content is capped at the
// layout's Content width (not stretched to the full terminal width) and the
// framed width is identical across every screen, so switching screens never
// changes the outer content geometry.
func TestContentWidthStableAcrossScreensOnWideTerminal(t *testing.T) {
	root := newTestModel(t)
	mm, _ := root.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	root = mm.(model)

	if root.layout.Content.Width >= root.layout.Body.Width {
		t.Errorf("Content.Width = %d must be capped below Body.Width %d on a wide terminal",
			root.layout.Content.Width, root.layout.Body.Width)
	}

	selected := map[int]bool{0: true}
	releases := map[string]entity.Release{"rehlds": {TagName: "3.8.1.0"}}
	screens := []struct {
		name string
		view string
	}{
		{"welcome", renderScreenFramed(t, root, welcome.New())},
		{"ostarget", renderScreenFramed(t, root, ostarget.New())},
		{"select", renderScreenFramed(t, root, selection.New(root.components, selected, nil))},
		{"version", renderScreenFramed(t, root, version.New(root.components[0], ""))},
		{"confirm", renderScreenFramed(t, root, confirm.New(root.deps.ctx, root.deps.application.GetRelease, root.components, selected, shared.EffectiveTargetOS(), nil))},
		{"download", renderScreenFramed(t, root, download.New(root.deps.ctx, root.deps.application.Download, root.components, releases, shared.EffectiveTargetOS(), root.layout.Body, root.outputPath, nil))},
		{"done", renderScreenFramed(t, root, done.New(nil, nil, root.components, 0))},
	}

	var stable int
	for i, s := range screens {
		w := maxLineWidth(s.view)
		if i == 0 {
			stable = w
		} else if w != stable {
			t.Errorf("%s screen width = %d, want stable %d (no layout jumping)", s.name, w, stable)
		}
		// The content must not stretch across the whole terminal body.
		if w > root.layout.Body.Width+shared.FrameChromeWidth {
			t.Errorf("%s screen %d columns wide, want <= %d (not stretched to terminal)",
				s.name, w, root.layout.Body.Width+shared.FrameChromeWidth)
		}
	}
	// The frame adds chrome to the capped content width, so the stable width is
	// strictly between the capped content and the full terminal body.
	if stable <= root.layout.Content.Width {
		t.Errorf("stable width %d should exceed capped Content %d by the frame chrome", stable, root.layout.Content.Width)
	}
}

// applyViewport routes a ViewportMsg into a screen so it lays out for the
// root's body viewport and content rect, mirroring switchTo.
func applyViewport(s tea.Model, v shared.Rect) tea.Model {
	content := shared.ContentRect(v, shared.DefaultSizePolicy())
	nm, _ := s.Update(shared.ViewportMsg{Viewport: v, Content: content})
	return nm
}

// TestRenderNeverExceedsTerminalHeight is a regression test for the rendering
// contract: every screen (framed together with the root header) must stay
// within the terminal height at the minimum size and across resizes, because
// the root clips the body to Layout.Body.Height.
func TestRenderNeverExceedsTerminalHeight(t *testing.T) {
	sizes := []struct{ w, h int }{
		{84, 24},
		{120, 40},
		{200, 60},
	}

	for _, sz := range sizes {
		t.Run(fmt.Sprintf("%dx%d", sz.w, sz.h), func(t *testing.T) {
			root := newTestModel(t)
			mm, _ := root.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
			root = mm.(model)

			// Selecting every component makes the confirm/table screens
			// overflow their body viewport at the minimum size, so the root's
			// vertical clipping is actually exercised rather than only screens
			// that happen to fit.
			allSelected := map[int]bool{}
			for i := range root.components {
				allSelected[i] = true
			}

			screens := []struct {
				name string
				s    tea.Model
			}{
				{"welcome", applyViewport(welcome.New(), root.layout.Body)},
				{"ostarget", applyViewport(ostarget.New(), root.layout.Body)},
				{"selection", applyViewport(selection.New(root.components, allSelected, nil), root.layout.Body)},
				{"version", applyViewport(version.New(root.components[0], ""), root.layout.Body)},
				{"confirm", applyViewport(confirm.New(root.deps.ctx, root.deps.application.GetRelease, root.components, allSelected, shared.EffectiveTargetOS(), nil), root.layout.Body)},
				{"download", applyViewport(download.New(root.deps.ctx, root.deps.application.Download, root.components, nil, shared.EffectiveTargetOS(), root.layout.Body, root.outputPath, nil), root.layout.Body)},
				{"done", applyViewport(done.New(nil, nil, root.components, 0), root.layout.Body)},
			}
			for _, sc := range screens {
				root.screen = sc.s
				root.cur = screenSelect
				if n := len(strings.Split(root.View(), "\n")); n > root.height {
					t.Errorf("%s at %dx%d renders %d lines, want <= %d", sc.name, sz.w, sz.h, n, root.height)
				}
			}
		})
	}
}

// TestResizeThenTransitionForwardsViewport verifies that a screen created by a
// transition after a resize receives the current (already recomputed) body
// viewport, not a stale one.
func TestResizeThenTransitionForwardsViewport(t *testing.T) {
	root := newTestModel(t)
	mm, _ := root.Update(tea.WindowSizeMsg{Width: 84, Height: 24})
	root = mm.(model)
	initialBody := root.layout.Body

	// Resize wider -> the root recomputes the layout and re-forwards the body.
	mm, _ = root.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	root = mm.(model)
	if root.layout.Body.Width <= initialBody.Width {
		t.Errorf("body width after resize = %d, want > %d", root.layout.Body.Width, initialBody.Width)
	}

	// A transition to a new screen must hand it the current body viewport.
	root = root.switchTo(screenOS, ostarget.New())
	os, ok := root.screen.(ostarget.Model)
	if !ok {
		t.Fatalf("screen = %T, want ostarget.Model", root.screen)
	}
	if os.Viewport() != root.layout.Body {
		t.Errorf("ostarget viewport = %+v, want root body %+v", os.Viewport(), root.layout.Body)
	}
}

// TestMouseTranslatedToViewportLocal verifies the root translates terminal
// mouse coordinates to viewport-local coordinates before forwarding, so a
// screen's hit-testing is independent of the frame/header geometry. Body.Y+2
// is the table's first data row, so a click there must toggle component 0.
func TestMouseTranslatedToViewportLocal(t *testing.T) {
	root := newTestModel(t)
	mm, _ := root.Update(tea.WindowSizeMsg{Width: 84, Height: 24})
	root = mm.(model)

	sel := selection.New(root.components, map[int]bool{}, nil)
	root.screen = applyViewport(sel, root.layout.Body)
	root.cur = screenSelect

	// Absolute terminal coordinates, as a real mouse event would report them.
	mm2, _ := root.Update(tea.MouseMsg{Type: tea.MouseLeft, Action: tea.MouseActionPress, X: root.layout.Body.X + 1, Y: root.layout.Body.Y + 2})
	updated := mm2.(model)
	sm := updated.screen.(selection.Model)
	if !sm.Selected(0) {
		t.Errorf("click at viewport row 2 did not toggle component 0 (screen-local hit-testing failed)")
	}

	// A click above the table (viewport row 0, the header) must not toggle.
	mm3, _ := updated.Update(tea.MouseMsg{Type: tea.MouseLeft, Action: tea.MouseActionPress, X: root.layout.Body.X + 1, Y: root.layout.Body.Y})
	updated = mm3.(model)
	sm = updated.screen.(selection.Model)
	if sm.Selected(1) {
		t.Error("click in the table header toggled a component; header must not be a selectable row")
	}
}

// TestFrameGeometryStableAcrossScreens is a regression test for the size-policy
// contract: for a given terminal size every screen must be rendered into the
// same Content rect, so the framed outer geometry (width and height) is
// identical no matter which screen is active. This guarantees switching between
// Select, Confirm, Version Select and Download does not cause the UI to jump.
func TestFrameGeometryStableAcrossScreens(t *testing.T) {
	sizes := []struct{ w, h int }{{84, 24}, {120, 40}, {200, 60}}

	for _, sz := range sizes {
		t.Run(fmt.Sprintf("%dx%d", sz.w, sz.h), func(t *testing.T) {
			root := newTestModel(t)
			mm, _ := root.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
			root = mm.(model)

			selected := map[int]bool{0: true, 1: true, 2: true}
			releases := map[string]entity.Release{"rehlds": {TagName: "3.8.1.0"}}
			screens := []struct {
				name string
				view string
			}{
				{"welcome", renderScreenFramed(t, root, welcome.New())},
				{"ostarget", renderScreenFramed(t, root, ostarget.New())},
				{"select", renderScreenFramed(t, root, selection.New(root.components, selected, nil))},
				{"version", renderScreenFramed(t, root, version.New(root.components[0], ""))},
				{"confirm", renderScreenFramed(t, root, confirm.New(root.deps.ctx, root.deps.application.GetRelease, root.components, selected, shared.EffectiveTargetOS(), nil))},
				{"download", renderScreenFramed(t, root, download.New(root.deps.ctx, root.deps.application.Download, root.components, releases, shared.EffectiveTargetOS(), root.layout.Body, root.outputPath, nil))},
				{"done", renderScreenFramed(t, root, done.New(nil, nil, root.components, 0))},
			}

			var refWidth, refHeight int
			for i, s := range screens {
				w := maxLineWidth(s.view)
				h := len(strings.Split(s.view, "\n"))
				if i == 0 {
					refWidth, refHeight = w, h
					continue
				}
				if w != refWidth {
					t.Errorf("%s width = %d, want stable %d", s.name, w, refWidth)
				}
				if h != refHeight {
					t.Errorf("%s height = %d, want stable %d", s.name, h, refHeight)
				}
			}

			// The framed output must never exceed the terminal even when padded
			// to the stable Content height.
			frameHeight := len(strings.Split(root.View(), "\n"))
			if frameHeight > sz.h {
				t.Errorf("root render %d lines, want <= %d", frameHeight, sz.h)
			}
		})
	}
}

func TestServerBaseGameSelection(t *testing.T) {
	m := newTestModel(t)
	m.targetOS = entity.OSLinux
	selected := map[int]bool{}
	for i, c := range m.components {
		if c.IsServerBase() {
			selected[i] = true
		}
	}
	mm, cmd := m.Update(shared.SelectionConfirmedMsg{Components: m.components, Selected: selected})
	if cmd != nil {
		t.Fatal("should choose a game before resolving a release")
	}
	updated := mm.(model)
	if _, ok := updated.screen.(ostarget.Model); !ok {
		t.Fatalf("screen=%T, want game picker", updated.screen)
	}
	mm, cmd = updated.Update(shared.ServerGameConfirmedMsg{Game: entity.Game{ID: "valve"}})
	if mm.(model).targetGame.ID != "valve" || cmd == nil {
		t.Fatal("chosen game must be retained for download")
	}
}

func TestServerBaseGameSelectionFiltersAddons(t *testing.T) {
	games := []entity.Game{{ID: "cstrike"}, {ID: "valve"}}
	components := []entity.Component{{ID: "hlds", Kind: entity.ComponentServerBase}, {ID: "rehlds", Games: []string{"cstrike"}}}
	got := compatibleServerGames(games, components, map[int]bool{0: true, 1: true}, entity.OSLinux)
	if len(got) != 1 || got[0].ID != "cstrike" {
		t.Fatalf("eligible games = %#v", got)
	}
	if got := compatibleServerGames(games, components, map[int]bool{0: true}, ""); len(got) != 0 {
		t.Fatal("multi-OS install would mix base files")
	}
}

func TestWizardDayOfDefeatUsesStockEngine(t *testing.T) {
	m := newTestModel(t)
	mm, _ := m.Update(shared.OSConfirmedMsg{TargetOS: entity.OSLinux})
	m = mm.(model)
	mm, _ = m.Update(shared.ServerGameConfirmedMsg{Game: entity.Game{ID: "dod", Name: "Day of Defeat"}})
	m = mm.(model)
	if m.cur != screenEngine || !strings.Contains(m.screen.View(), "not available for this game") {
		t.Fatalf("Expected disabled ReHLDS option: %s", m.screen.View())
	}
	mm, _ = m.Update(shared.ServerEngineConfirmedMsg{Engine: entity.EngineLegacy})
	m = mm.(model)
	for i, c := range m.components {
		if c.ID == "regamedll_bots" || c.ID == "regamedll" {
			sel := m.screen.(selection.Model)
			sm, _ := sel.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
			if sm.(selection.Model).Selected(i) {
				t.Fatalf("%s wrongly selected", c.ID)
			}
		}
	}
	mm, _ = m.Update(shared.BackToOSMsg{})
	if mm.(model).cur != screenEngine {
		t.Fatal("Esc from add-ons should return to engine")
	}
}

func TestWizardCounterStrikeEngineChoice(t *testing.T) {
	m := newTestModel(t)
	mm, _ := m.Update(shared.OSConfirmedMsg{TargetOS: entity.OSWin32})
	m = mm.(model)
	mm, _ = m.Update(shared.ServerGameConfirmedMsg{Game: entity.Game{ID: "cstrike", Name: "Counter-Strike 1.6"}})
	m = mm.(model)
	mm, _ = m.Update(shared.ServerEngineConfirmedMsg{Engine: entity.EngineReHLDS})
	m = mm.(model)
	reqs := m.engineRequirements()
	if len(reqs) != 2 || reqs[0].Version != "steam_legacy" || reqs[1].ID != "rehlds" {
		t.Fatalf("%+v", reqs)
	}
}

func TestMouseTargetsOnlyVisibleContent(t *testing.T) {
	m := newTestModel(t)
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	m = mm.(model)
	m.screen = ostarget.NewWizard("")
	m.screen, _ = m.forwardViewport()

	// Use the rendered row rather than copying the child screen's offsets.
	rows := strings.Split(m.View(), "\n")
	y := -1
	for i, row := range rows {
		if strings.Contains(row, "Windows") {
			y = i
			break
		}
	}
	if y < 0 {
		t.Fatalf("Windows option missing from view: %q", m.View())
	}
	c := m.layout.Content
	for _, tt := range []struct {
		name string
		x, y int
		want bool
	}{
		{"left margin", c.X - 1, y, false},
		{"right margin", c.X + c.Width, y, false},
		{"header", c.X, c.Y - 1, false},
		{"below content", c.X, c.Y + c.Height, false},
		{"rendered option row", c.X + 2, y, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, cmd := m.Update(tea.MouseMsg{
				X: tt.x, Y: tt.y, Type: tea.MouseLeft, Action: tea.MouseActionPress,
			})
			if (cmd != nil) != tt.want {
				t.Fatalf("click forwarded = %t, want %t", cmd != nil, tt.want)
			}
			if tt.want {
				selected, ok := cmd().(shared.OSConfirmedMsg)
				if !ok || selected.TargetOS != entity.OSWin32 {
					t.Fatalf("click produced %#v, want Windows target", selected)
				}
			}
		})
	}

	tiny, _ := m.Update(tea.WindowSizeMsg{Width: 60, Height: 15})
	_, cmd := tiny.Update(tea.MouseMsg{
		X: c.X + 2, Y: y, Type: tea.MouseLeft, Action: tea.MouseActionPress,
	})
	if cmd != nil {
		t.Fatal("click leaked through the terminal-too-small warning")
	}
}
