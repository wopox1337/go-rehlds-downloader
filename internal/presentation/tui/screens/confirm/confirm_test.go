package confirm

import (
	"context"
	"fmt"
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
	m := New(context.Background(), a.GetRelease, components, map[int]bool{0: true, 1: true}, shared.EffectiveTargetOS(), nil)
	m.viewport = shared.Rect{Width: 100, Height: 30}
	m.help.Width = 100
	return m
}

// TestCanDownload gates the start of a download on a successful resolution.
func TestCanDownload(t *testing.T) {
	m := newTestModel(t)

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

// TestReleasesResolved verifies a resolution message updates the state.
func TestReleasesResolved(t *testing.T) {
	m := newTestModel(t)
	m.resolving = true

	mm, cmd := m.Update(releasesResolvedMsg{
		releases: map[string]entity.Release{m.components[0].ID: {TagName: "3.13.0.779"}},
		err:      nil,
	})
	if cmd != nil {
		t.Errorf("Update(releasesResolvedMsg) cmd = %v, want nil", cmd)
	}
	updated := mm.(Model)
	if updated.resolving {
		t.Error("resolving should be false after resolution")
	}
	if updated.releaseTag(m.components[0].ID) != "3.13.0.779" {
		t.Errorf("release tag = %q, want 3.13.0.779", updated.releaseTag(m.components[0].ID))
	}
}

// TestReleasesResolvedError verifies a resolution failure blocks the download.
func TestReleasesResolvedError(t *testing.T) {
	m := newTestModel(t)

	m.Update(releasesResolvedMsg{err: fmt.Errorf("rate limited")})
	if m.canDownload() {
		t.Error("canDownload should be false after a resolution error")
	}
}

// TestConfirmViewRenders ensures the confirmation step lists the selected
// components.
func TestConfirmViewRenders(t *testing.T) {
	m := newTestModel(t)
	m.resolving = false

	view := m.View()
	if !strings.Contains(view, m.components[0].Name) {
		t.Errorf("confirm view missing %s", m.components[0].Name)
	}
	if !strings.Contains(view, m.components[1].Name) {
		t.Errorf("confirm view missing %s", m.components[1].Name)
	}
}

// TestConfirmViewEmptySelection renders the empty-selection hint.
func TestConfirmViewEmptySelection(t *testing.T) {
	m := newTestModel(t)
	m.selected = nil

	view := m.View()
	if !strings.Contains(view, "Nothing selected") {
		t.Errorf("confirm view missing empty-selection hint: %q", view)
	}
}

// TestConfirmViewShowsVersions ensures the confirm screen lists the resolved
// version tags so the user can verify what will be downloaded.
func TestConfirmViewShowsVersions(t *testing.T) {
	m := newTestModel(t)
	m.resolving = false
	m.releases = map[string]entity.Release{
		m.components[0].ID: {TagName: "3.13.0.779"},
		m.components[1].ID: {TagName: "5.30.0.700"},
	}

	view := m.View()
	if !strings.Contains(view, "3.13.0.779") {
		t.Errorf("confirm view missing release tag for %s", m.components[0].ID)
	}
	if !strings.Contains(view, "5.30.0.700") {
		t.Errorf("confirm view missing release tag for %s", m.components[1].ID)
	}
}

// TestConfirmViewResolving ensures the confirm screen announces version
// resolution and does not hint at starting the download yet.
func TestConfirmViewResolving(t *testing.T) {
	m := newTestModel(t)

	view := m.View()
	if !strings.Contains(view, "Resolving latest versions") {
		t.Errorf("confirm view missing resolution hint: %q", view)
	}
}

// TestConfirmViewResolutionError ensures a resolution failure is shown and the
// download stays blocked.
func TestConfirmViewResolutionError(t *testing.T) {
	m := newTestModel(t)
	m.resolveErr = fmt.Errorf("rate limited")

	view := m.View()
	if !strings.Contains(view, "rate limited") {
		t.Errorf("confirm view missing resolution error: %q", view)
	}
	if m.canDownload() {
		t.Error("canDownload should be false after a resolution error")
	}
}

// TestConfirmStartBlockedWhileResolving verifies enter on the confirm screen
// does not start a download until the versions are resolved.
func TestConfirmStartBlockedWhileResolving(t *testing.T) {
	m := newTestModel(t)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Errorf("Update(Enter) cmd = %v, want nil while resolving", cmd)
	}
}

// TestConfirmEnterStartsDownload verifies Enter after a successful resolution
// emits DownloadRequestedMsg with the releases.
func TestConfirmEnterStartsDownload(t *testing.T) {
	m := newTestModel(t)
	mm, _ := m.Update(releasesResolvedMsg{
		releases: map[string]entity.Release{m.components[0].ID: {TagName: "1.0.0"}},
		err:      nil,
	})
	m = mm.(Model)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Update(Enter) returned nil cmd after resolution")
	}
	msg, ok := cmd().(shared.DownloadRequestedMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want shared.DownloadRequestedMsg", cmd())
	}
	if msg.Releases[m.components[0].ID].TagName != "1.0.0" {
		t.Errorf("releases missing tag 1.0.0: %v", msg.Releases)
	}
	if len(msg.Components) != 2 {
		t.Errorf("Components len = %d, want 2", len(msg.Components))
	}
}

// TestConfirmTargetOSForwarded verifies the chosen target OS is carried into
// DownloadRequestedMsg so the download screen filters sources accordingly.
func TestConfirmTargetOSForwarded(t *testing.T) {
	m := newTestModel(t)
	m.targetOS = entity.OSWin32
	mm, _ := m.Update(releasesResolvedMsg{
		releases: map[string]entity.Release{m.components[0].ID: {TagName: "1.0.0"}},
		err:      nil,
	})
	m = mm.(Model)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Update(Enter) returned nil cmd after resolution")
	}
	msg, ok := cmd().(shared.DownloadRequestedMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want shared.DownloadRequestedMsg", cmd())
	}
	if msg.TargetOS != entity.OSWin32 {
		t.Errorf("DownloadRequestedMsg.TargetOS = %q, want win32", msg.TargetOS)
	}
}

// TestBackEmitsBackMsg verifies esc returns to selection with the state.
func TestBackEmitsBackMsg(t *testing.T) {
	m := newTestModel(t)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("Update(esc) returned nil cmd")
	}
	msg, ok := cmd().(shared.BackMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want shared.BackMsg", cmd())
	}
	if !msg.Selected[0] || !msg.Selected[1] {
		t.Errorf("BackMsg lost selection: %v", msg.Selected)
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

// TestComponentTableRows verifies the shared table lists the selected
// components with their release.
func TestComponentTableRows(t *testing.T) {
	m := newTestModel(t)
	m.resolving = false
	m.releases = map[string]entity.Release{
		m.components[0].ID: {TagName: "3.13.0.779"},
		m.components[1].ID: {TagName: "5.30.0.700"},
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

	m.resolving = true
	rows = m.componentRows()
	if !strings.Contains(rows[0][2], "Resolving") {
		t.Errorf("resolving status = %q, want a Resolving marker", rows[0][2])
	}
}

func TestComponentRowsShowsInstallAndPatchActions(t *testing.T) {
	m := newTestModel(t)
	m.resolving = false
	m.selected = map[int]bool{0: true}
	m.components = []entity.Component{{ID: "rehlds", Name: "ReHLDS", Sources: []entity.ComponentSource{{URL: "https://example.com/rehlds"}}, InstallPlan: entity.InstallPlan{{Kind: entity.OpExtract, From: "*.zip", To: "bin"}, {Kind: entity.OpPatch, File: "liblist.gam", Action: entity.PatchAppendUnique, Value: "mod"}}}}

	rows := m.componentRows()
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	if !strings.Contains(rows[0][2], "install") || !strings.Contains(rows[0][2], "patch") {
		t.Fatalf("expected action status mention install and patch, got %q", rows[0][2])
	}
}

// TestDebugRenderConfirm20 renders the Confirm screen at 80x20 and logs
// the top lines to diagnose vertical clipping.
func TestDebugRenderConfirm20(t *testing.T) {
	m := newTestModel(t)
	m.viewport = shared.Rect{Width: 80, Height: 20}
	m.help.Width = 80

	view := m.View()
	lines := splitLinesLocal(view)
	t.Logf("total lines = %d", len(lines))
	for i := 0; i < len(lines) && i < 20; i++ {
		t.Logf("%2d: %s", i, lines[i])
	}
}

// TestDebugRenderConfirmWithSelection20 renders the Confirm screen with two
// selected components to see whether the component list fits in 20 lines.
func TestDebugRenderConfirmWithSelection20(t *testing.T) {
	m := newTestModel(t)
	m.viewport = shared.Rect{Width: 80, Height: 20}
	m.help.Width = 80
	m.resolving = false
	m.releases = map[string]entity.Release{
		m.components[0].ID: {TagName: "1.2.3"},
		m.components[1].ID: {TagName: "4.5.6"},
	}

	view := m.View()
	lines := splitLinesLocal(view)
	t.Logf("total lines = %d", len(lines))
	for i := 0; i < len(lines) && i < 30; i++ {
		t.Logf("%2d: %s", i, lines[i])
	}
}

// splitLinesLocal splits a string into lines handling \n and \r\n.
func splitLinesLocal(s string) []string {
	var out []string
	cur := ""
	for i := 0; i < len(s); i++ {
		if s[i] == '\r' {
			continue
		}
		if s[i] == '\n' {
			out = append(out, cur)
			cur = ""
			continue
		}
		cur += string(s[i])
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// TestConfirmScrollHint verifies a small content window turns the component
// list scrollable and shows a hint pointing at the hidden rows.
func TestConfirmScrollHint(t *testing.T) {
	m := newTestModel(t)
	m.resolving = false
	m.releases = map[string]entity.Release{
		m.components[0].ID: {TagName: "1.0.0"},
		m.components[1].ID: {TagName: "2.0.0"},
	}

	// Position the screen into a tight window: only one table row fits.
	mm, _ := m.Update(shared.ViewportMsg{
		Viewport: shared.Rect{Width: 100, Height: 5},
		Content:  shared.Rect{Width: 100, Height: 5},
	})
	m = mm.(Model)

	view := m.View()
	if !strings.Contains(view, "▼ 1 below") {
		t.Errorf("confirm view with a small window missing scroll hint: %q", view)
	}
	// The first row is visible.
	if !strings.Contains(view, m.components[0].Name) {
		t.Errorf("confirm view should show the first component: %q", view)
	}
}

// TestConfirmScrollDownRevealsRows verifies pressing down moves the window so
// later rows become visible.
func TestConfirmScrollDownRevealsRows(t *testing.T) {
	m := newTestModel(t)
	m.resolving = false
	m.releases = map[string]entity.Release{
		m.components[0].ID: {TagName: "1.0.0"},
		m.components[1].ID: {TagName: "2.0.0"},
	}
	mm, _ := m.Update(shared.ViewportMsg{
		Viewport: shared.Rect{Width: 100, Height: 5},
		Content:  shared.Rect{Width: 100, Height: 5},
	})
	m = mm.(Model)

	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = mm.(Model)

	view := m.View()
	if !strings.Contains(view, m.components[1].Name) {
		t.Errorf("after Down the confirm view should show the second component: %q", view)
	}
	if !strings.Contains(view, "▲ 1 above") {
		t.Errorf("after Down the hint should point above: %q", view)
	}
}

// TestConfirmMouseWheelScrolls verifies the mouse wheel moves the window.
func TestConfirmMouseWheelScrolls(t *testing.T) {
	m := newTestModel(t)
	m.resolving = false
	m.releases = map[string]entity.Release{
		m.components[0].ID: {TagName: "1.0.0"},
		m.components[1].ID: {TagName: "2.0.0"},
	}
	mm, _ := m.Update(shared.ViewportMsg{
		Viewport: shared.Rect{Width: 100, Height: 5},
		Content:  shared.Rect{Width: 100, Height: 5},
	})
	m = mm.(Model)

	mm, _ = m.Update(tea.MouseEvent{Type: tea.MouseWheelDown})
	m = mm.(Model)

	view := m.View()
	if !strings.Contains(view, m.components[1].Name) {
		t.Errorf("after wheel-down the confirm view should show the second component: %q", view)
	}
}
