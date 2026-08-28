package shared

import (
	"strings"
	"testing"
)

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

func TestClipToHeight(t *testing.T) {
	body := "a\nb\nc\nd"
	short := "x\ny"
	// width 100 is wider than every line, so rows == logical lines.
	cases := []struct {
		name  string
		in    string
		width int
		max   int
		lines int
		clips bool
	}{
		{"fits exactly", body, 100, 4, 4, false},
		{"shorter than limit untouched", short, 100, 10, 2, false},
		{"clips overflow", body, 100, 2, 2, true},
		{"clips overflow single", body, 100, 1, 1, true},
		{"zero limit empty", body, 100, 0, -1, false},
		{"negative limit empty", body, 100, -1, -1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ClipToHeight(c.in, c.width, c.max)
			if c.lines < 0 {
				if got != "" {
					t.Errorf("ClipToHeight(%q,%d,%d) = %q, want empty", c.in, c.width, c.max, got)
				}
				return
			}
			if n := len(strings.Split(got, "\n")); n != c.lines {
				t.Errorf("ClipToHeight(%q,%d,%d) = %d rows, want %d", c.in, c.width, c.max, n, c.lines)
			}
			if c.clips && !strings.HasSuffix(got, "…") {
				t.Errorf("clipped output missing ellipsis: %q", got)
			}
			if !c.clips && strings.Contains(got, "…") {
				t.Errorf("unclipped output has ellipsis: %q", got)
			}
		})
	}
}

// TestClipToHeightAccountsForWrapping verifies the rendered-row budget accounts
// for a single logical line wrapping to several terminal rows at the width, so
// the output is bounded by maxLines terminal rows and never by logical lines.
func TestClipToHeightAccountsForWrapping(t *testing.T) {
	// "aaaaaaaaaa" is 10 chars; at width 5 it wraps to 2 terminal rows.

	// max 2 rows: reserved 1 for the ellipsis, and the 2-row line alone
	// exceeds the 1-row budget, so nothing content survives.
	if got := ClipToHeight("aaaaaaaaaa\nb", 5, 2); got != "…" {
		t.Errorf("wrapping max2 = %q, want ellipsis-only", got)
	}

	// max 3 rows: "aaaaaaaaaa" (2 rows) fits the 2-row budget; the next line
	// would overflow, so it is clipped and the ellipsis becomes row 3.
	if got := ClipToHeight("aaaaaaaaaa\nb\nc", 5, 3); got != "aaaaaaaaaa\n…" {
		t.Errorf("wrapping max3 = %q, want %q", got, "aaaaaaaaaa\n…")
	}

	// A wrapping body whose total rows fit exactly within maxLines is untouched.
	if got := ClipToHeight("aaaaaaaaaa\nb", 5, 3); got != "aaaaaaaaaa\nb" {
		t.Errorf("wrapping fits = %q, want unchanged", got)
	}
}

func TestContentRectCapsWidthOnWideTerminal(t *testing.T) {
	// At a wide terminal the body is wider than the policy's MaxWidth, so the
	// content width is capped and the content rect is centered within the body.
	l := NewLayout(200, 60)
	pol := DefaultSizePolicy()
	if l.Content.Width != pol.MaxWidth {
		t.Errorf("Content.Width = %d, want MaxWidth %d", l.Content.Width, pol.MaxWidth)
	}
	if l.Content.Width > l.Body.Width {
		t.Errorf("content %d wider than body %d", l.Content.Width, l.Body.Width)
	}
	wantX := l.Body.X + (l.Body.Width-l.Content.Width)/2
	if l.Content.X != wantX {
		t.Errorf("Content.X = %d, want centered %d", l.Content.X, wantX)
	}
}

func TestContentRectFillsBodyAtMinimum(t *testing.T) {
	// At the minimum terminal the body is narrower than MaxWidth, so the content
	// fills the body (no cap, no centering offset).
	l := NewLayout(84, 24)
	if l.Content.Width != l.Body.Width {
		t.Errorf("Content.Width = %d, want body %d at minimum", l.Content.Width, l.Body.Width)
	}
	if l.Content.X != l.Body.X {
		t.Errorf("Content.X = %d, want body.X %d at minimum (no offset)", l.Content.X, l.Body.X)
	}
	if l.Content.Height != l.Body.Height {
		t.Errorf("Content.Height = %d, want body %d", l.Content.Height, l.Body.Height)
	}
}

func TestContentNeverForcedAboveAvailableWidth(t *testing.T) {
	// On a very narrow body the MinWidth floor must not push the content wider
	// than the available body width.
	body := Rect{Width: 30, Height: 20}
	pol := SizePolicy{MinWidth: 84, MaxWidth: 100, MinHeight: 0, MaxHeight: 0}
	got := ContentRect(body, pol)
	if got.Width != 30 {
		t.Errorf("Content.Width = %d, want available 30 (min must not exceed body)", got.Width)
	}
}

func TestContentRectRecomputesOnResize(t *testing.T) {
	// Resizing across the MaxWidth boundary must recompute Content: a terminal
	// just above the minimum yields Content == Body, while a wide terminal caps
	// Content at MaxWidth.
	narrow := NewLayout(84, 24)
	wide := NewLayout(200, 60)
	if narrow.Content.Width != narrow.Body.Width {
		t.Errorf("narrow Content.Width = %d, want body %d", narrow.Content.Width, narrow.Body.Width)
	}
	if wide.Content.Width != DefaultSizePolicy().MaxWidth {
		t.Errorf("wide Content.Width = %d, want MaxWidth %d", wide.Content.Width, DefaultSizePolicy().MaxWidth)
	}
	if wide.Content.Width == narrow.Content.Width {
		t.Errorf("resize did not change Content width (%d)", wide.Content.Width)
	}
}
