package welcome

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
)

func TestViewRendersIntro(t *testing.T) {
	m := New()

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

func TestEnterAdvancesToSelection(t *testing.T) {
	m := New()

	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if _, ok := mm.(Model); !ok {
		t.Fatalf("Update returned %T, want Model", mm)
	}
	if cmd == nil {
		t.Fatal("Update(Enter) returned nil cmd")
	}
	if _, ok := cmd().(shared.ContinueMsg); !ok {
		t.Errorf("cmd() = %T, want shared.ContinueMsg", cmd())
	}
}

func TestQuitProducesQuitMsg(t *testing.T) {
	m := New()

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil {
		t.Fatal("Update(q) returned nil cmd")
	}
	if _, ok := cmd().(shared.QuitMsg); !ok {
		t.Errorf("cmd() = %T, want shared.QuitMsg", cmd())
	}
}

func TestViewportSetsHelpWidth(t *testing.T) {
	m := New()

	mm, _ := m.Update(shared.ViewportMsg{Viewport: shared.Rect{Width: 100, Height: 30}, Content: shared.Rect{Width: 100, Height: 30}})
	updated := mm.(Model)
	if updated.help.Width != 100 {
		t.Errorf("help.Width = %d, want 100", updated.help.Width)
	}
	if updated.viewport.Width != 100 {
		t.Errorf("viewport.Width = %d, want 100", updated.viewport.Width)
	}
}

func TestDiagnosticsIsOptionalAtWelcome(t *testing.T) {
	key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("t")}
	disabled := New()
	if _, cmd := disabled.Update(key); cmd != nil {
		t.Fatal("unconfigured welcome emitted toggle")
	}
	available := disabled.WithAnalytics(true, false)
	if !strings.Contains(available.View(), "Early builds: optional diagnostics") ||
		!strings.Contains(available.View(), "for this run (OFF)") {
		t.Fatal(available.View())
	}
	if _, cmd := available.Update(key); cmd == nil {
		t.Fatal("toggle missing")
	} else if _, ok := cmd().(shared.AnalyticsToggleMsg); !ok {
		t.Fatal("wrong message")
	}
	if !strings.Contains(available.WithAnalytics(true, true).View(), "Turn off diagnostics") {
		t.Fatal("not reversible")
	}
}
