package ostarget

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
)

func TestNewDefaultsToAll(t *testing.T) {
	m := New()
	if m.cursor != 0 {
		t.Errorf("cursor = %d, want 0 (All)", m.cursor)
	}
	if m.TargetOS() != "" {
		t.Errorf("TargetOS() = %q, want empty (all)", m.TargetOS())
	}
}

func TestEnterConfirmsAll(t *testing.T) {
	m := New()

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Update(Enter) returned nil cmd")
	}
	msg, ok := cmd().(shared.OSConfirmedMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want shared.OSConfirmedMsg", cmd())
	}
	if msg.TargetOS != "" {
		t.Errorf("OSConfirmedMsg.TargetOS = %q, want empty (all)", msg.TargetOS)
	}
}

func TestSpaceConfirmsHighlighted(t *testing.T) {
	m := New()
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = mm.(Model)
	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")})
	m = mm.(Model)

	if got := m.TargetOS(); got != entity.OSLinux {
		t.Errorf("after down+space TargetOS = %q, want linux", got)
	}
}

func TestEscEmitsBackToWelcome(t *testing.T) {
	m := New()

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("Update(Esc) returned nil cmd")
	}
	if _, ok := cmd().(shared.BackToWelcomeMsg); !ok {
		t.Errorf("cmd() = %T, want shared.BackToWelcomeMsg", cmd())
	}
}

func TestCursorNavigation(t *testing.T) {
	m := New()
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = mm.(Model)
	if got := m.TargetOS(); got != entity.OSLinux {
		t.Errorf("after down TargetOS = %q, want linux", got)
	}
	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = mm.(Model)
	if got := m.TargetOS(); got != entity.OSWin32 {
		t.Errorf("after down down TargetOS = %q, want win32", got)
	}
	// clamped at the last option
	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = mm.(Model)
	if got := m.TargetOS(); got != entity.OSWin32 {
		t.Errorf("down past end TargetOS = %q, want win32", got)
	}
	// up wraps back
	mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = mm.(Model)
	if got := m.TargetOS(); got != entity.OSLinux {
		t.Errorf("after up TargetOS = %q, want linux", got)
	}
}

func TestViewRendersOptions(t *testing.T) {
	m := New()
	view := m.View()

	for _, want := range []string{"All", "Linux", "Win32"} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q: %q", want, view)
		}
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

func TestMouseClickSelectsOption(t *testing.T) {
	m := New()

	mm, cmd := m.Update(tea.MouseMsg{Type: tea.MouseLeft, Action: tea.MouseActionPress, X: 2, Y: optionRowOffset + 1})
	if cmd == nil {
		t.Fatal("Update(click on Linux) returned nil cmd")
	}
	m = mm.(Model)
	if m.cursor != 1 {
		t.Errorf("cursor = %d, want 1 (Linux)", m.cursor)
	}
	if m.TargetOS() != entity.OSLinux {
		t.Errorf("TargetOS() = %q, want linux", m.TargetOS())
	}
	if _, ok := cmd().(shared.OSConfirmedMsg); !ok {
		t.Errorf("cmd() = %T, want shared.OSConfirmedMsg", cmd())
	}
}

func TestMouseClickOutsideOptionsDoesNothing(t *testing.T) {
	m := New()

	mm, cmd := m.Update(tea.MouseMsg{Type: tea.MouseLeft, Action: tea.MouseActionPress, X: 2, Y: optionRowOffset + len(m.options)})
	if cmd != nil {
		t.Fatal("Update(click below options) returned non-nil cmd")
	}
	m = mm.(Model)
	if m.cursor != 0 {
		t.Errorf("cursor = %d, want 0 unchanged", m.cursor)
	}
}

func TestMouseMotionHighlightsOption(t *testing.T) {
	m := New()

	mm, cmd := m.Update(tea.MouseMsg{Type: tea.MouseMotion, X: 2, Y: optionRowOffset + 2})
	if cmd != nil {
		t.Fatal("Update(motion) returned non-nil cmd")
	}
	m = mm.(Model)
	if m.cursor != 2 {
		t.Errorf("cursor = %d, want 2 (Win32)", m.cursor)
	}
	if m.TargetOS() != entity.OSWin32 {
		t.Errorf("TargetOS() = %q, want win32", m.TargetOS())
	}
}

func TestMouseWheelMovesCursor(t *testing.T) {
	m := New()

	mm, _ := m.Update(tea.MouseMsg{Type: tea.MouseWheelDown})
	m = mm.(Model)
	if m.TargetOS() != entity.OSLinux {
		t.Errorf("after wheel down TargetOS = %q, want linux", m.TargetOS())
	}

	mm, _ = m.Update(tea.MouseMsg{Type: tea.MouseWheelUp})
	m = mm.(Model)
	if m.TargetOS() != "" {
		t.Errorf("after wheel up TargetOS = %q, want empty (all)", m.TargetOS())
	}
}

func TestWizardDefaultIsASinglePlatform(t *testing.T) {
	m := NewWizard("")
	if m.TargetOS() != shared.EffectiveTargetOS() || m.TargetOS() == "" {
		t.Fatal(m.TargetOS())
	}
	if got := NewWizard(entity.OSWin32).TargetOS(); got != entity.OSWin32 {
		t.Fatal(got)
	}
	if got := NewWizard(entity.OSLinux).TargetOS(); got != entity.OSLinux {
		t.Fatal(got)
	}
}
