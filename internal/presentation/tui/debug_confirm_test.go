package tui

import (
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// TestDebugRenderConfirm20 renders the Confirm screen at 80x20 and logs
// the top lines to diagnose vertical clipping.
func TestDebugRenderConfirm20(t *testing.T) {
	a, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	m := newModel(nil, a)
	m.screen = screenConfirm
	m.width = 80
	m.height = 20
	m.help.Width = 80

	view := m.View()
	lines := splitLinesLocal(view)
	t.Logf("total lines = %d", len(lines))
	for i := 0; i < len(lines) && i < 20; i++ {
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

// TestDebugRenderConfirmWithSelection20 renders the Confirm screen with two
// selected components to see whether the component list fits in 20 lines.
func TestDebugRenderConfirmWithSelection20(t *testing.T) {
	a, err := app.New(app.Options{})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	m := newModel(nil, a)
	m.screen = screenConfirm
	m.width = 80
	m.height = 20
	m.help.Width = 80

	// Select two components and provide releases so the componentListView
	// renders rows on the confirm screen.
	if len(m.components) < 2 {
		t.Skip("not enough components in test fixture")
	}
	m.selected[0] = true
	m.selected[1] = true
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
