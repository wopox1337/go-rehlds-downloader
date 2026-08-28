package shared

import "testing"

func TestNewLayoutAtMinimum(t *testing.T) {
	l := NewLayout(84, 24)

	// The body viewport is the terminal minus the frame chrome and header.
	if l.Body.Width != 84-FrameChromeWidth {
		t.Errorf("Body.Width = %d, want %d", l.Body.Width, 84-FrameChromeWidth)
	}
	// Header (title + tabs + subtitle + blank) plus top frame chrome kicks in
	// at the top, bottom frame chrome at the bottom.
	if l.Header.Y != FrameTopChrome {
		t.Errorf("Header.Y = %d, want %d", l.Header.Y, FrameTopChrome)
	}
	if want := 24 - l.Header.Y - headerLines - FrameBottomChrome; l.Body.Height != want {
		t.Errorf("Body.Height = %d, want %d", l.Body.Height, want)
	}
}

func TestNewLayoutUsesAdditionalWidth(t *testing.T) {
	// A wider terminal must produce a wider body viewport: 84 is only the
	// minimum, not a cap.
	narrow := NewLayout(84, 24)
	wide := NewLayout(160, 24)

	if wide.Body.Width <= narrow.Body.Width {
		t.Errorf("wide Body.Width = %d, want > narrow %d", wide.Body.Width, narrow.Body.Width)
	}
	if wide.Body.Width != 160-FrameChromeWidth {
		t.Errorf("wide Body.Width = %d, want %d", wide.Body.Width, 160-FrameChromeWidth)
	}
}

func TestNewLayoutStoresTerminalSize(t *testing.T) {
	l := NewLayout(120, 40)
	if l.TerminalWidth != 120 || l.TerminalHeight != 40 {
		t.Errorf("terminal = %dx%d, want 120x40", l.TerminalWidth, l.TerminalHeight)
	}
}

func TestNewLayoutBodyNeverNegative(t *testing.T) {
	l := NewLayout(8, 8)
	if l.Body.Width < 1 || l.Body.Height < 1 {
		t.Errorf("body must be at least 1x1, got %dx%d", l.Body.Width, l.Body.Height)
	}
}
