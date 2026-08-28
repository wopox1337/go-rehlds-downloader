package shared

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Rect is a viewport region in terminal character cells. Coordinates are
// zero-based from the top-left of the terminal.
type Rect struct {
	X      int
	Y      int
	Width  int
	Height int
}

// Layout is the root-owned application layout. The root model owns the
// terminal dimensions, the shared frame and the header, and hands each active
// screen only its Body viewport so a screen never has to know about the outer
// application chrome.
type Layout struct {
	// TerminalWidth / TerminalHeight are the actual terminal dimensions.
	TerminalWidth  int
	TerminalHeight int

	// Header is the region the root chrome (title, tabs, subtitle) occupies.
	Header Rect

	// Body is the viewport handed to the active screen.
	Body Rect

	// Footer is reserved for future use (e.g. global controls / panes, #26).
	Footer Rect
}

// Layout constants describe the root chrome. They are owned by the layout
// layer only; individual screens must never hardcode them.
const (
	// FrameChromeWidth is the horizontal space the frame style reserves around
	// its content: rounded border (1+1), padding (1+1) and margin (2+2).
	FrameChromeWidth = 8

	// FrameTopChrome / FrameBottomChrome are the vertical rows occupied by the
	// frame's top border+margin and bottom border+margin (margin 1 top/bottom
	// + border 1 top/bottom).
	FrameTopChrome    = 2
	FrameBottomChrome = 2

	// headerLines is the vertical space the header block occupies above the
	// body: title (1), step bar (1), subtitle (1) and a blank separator (1).
	headerLines = 4
)

// NewLayout computes the application layout for a terminal of the given size.
// The body viewport excludes the frame chrome and the header, so screens can
// lay out relative to it without knowing about the outer application surface.
func NewLayout(width, height int) Layout {
	l := Layout{
		TerminalWidth:  width,
		TerminalHeight: height,
	}

	bodyWidth := width - FrameChromeWidth
	if bodyWidth < 1 {
		bodyWidth = 1
	}

	headerTop := FrameTopChrome
	headerHeight := headerLines
	l.Header = Rect{
		X:      0,
		Y:      headerTop,
		Width:  width,
		Height: headerHeight,
	}

	bodyTop := headerTop + headerHeight
	bodyHeight := height - bodyTop - FrameBottomChrome
	if bodyHeight < 1 {
		bodyHeight = 1
	}
	l.Body = Rect{
		X:      FrameChromeWidth / 2,
		Y:      bodyTop,
		Width:  bodyWidth,
		Height: bodyHeight,
	}

	return l
}

// ClipToHeight constrains rendered content to at most maxLines *terminal rows*,
// so the body viewport's Height is an enforced rendering constraint rather than
// only a declared region. Because a single logical line may wrap to several
// terminal rows at the given width, the row count accounts for wrapping: each
// line contributes ceil(display_width/width) rows, matching how the terminal
// would lay the body out at that width.
//
// Content beyond the limit is dropped and the ellipsis becomes the final line,
// so the kept output is never taller than maxLines rows. Whole logical lines
// are preserved (so ANSI is never split mid-line); consequently a single line
// that alone exceeds the budget is dropped rather than partially shown. A
// trailing blank line from the input is trimmed so it never counts as an extra
// row. Rows are estimated conservatively (hard char-wrap upper bound), so the
// result is guaranteed to fit even when word-wrap would produce fewer rows.
func ClipToHeight(s string, width, maxLines int) string {
	if maxLines <= 0 {
		return ""
	}
	if width < 1 {
		width = 1
	}
	body := strings.TrimRight(s, "\n")
	if body == "" {
		return ""
	}
	lines := strings.Split(body, "\n")

	total := 0
	for _, ln := range lines {
		total += renderedRows(ln, width)
	}
	if total <= maxLines {
		return body
	}
	if maxLines <= 1 {
		return "…"
	}

	// Keep whole logical lines while they fit below the ellipsis row, which
	// reserves the final row for the clip marker.
	budget := maxLines - 1
	rows := 0
	end := 0
	for i, ln := range lines {
		r := renderedRows(ln, width)
		if rows+r > budget {
			break
		}
		rows += r
		end = i + 1
	}
	if end == 0 {
		return "…"
	}
	return strings.Join(lines[:end], "\n") + "\n…"
}

// renderedRows returns the number of terminal rows a single logical line
// occupies when rendered at the given width: an empty or zero-width line is one
// row, otherwise ceil(display_width/width) with a minimum of one.
func renderedRows(ln string, width int) int {
	w := lipgloss.Width(ln)
	if w <= 0 {
		return 1
	}
	rows := w / width
	if w%width != 0 {
		rows++
	}
	return rows
}
