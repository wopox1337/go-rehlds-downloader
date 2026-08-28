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

// SizePolicy is the single global, layout-layer-owned configuration of the
// application content dimensions. It intentionally owns every min/max bound so
// individual screens never decide their own outer size: screens receive the
// computed Content rect and lay out their widgets relative to it. A zero value
// for a bound means "no limit in that direction".
type SizePolicy struct {
	MinWidth  int
	MaxWidth  int
	MinHeight int
	MaxHeight int
}

// DefaultSizePolicy is the single, deterministic content contract. It caps the
// content width and height so wide/tall terminals do not stretch the UI across
// the whole screen, and it provides a stable minimum for both dimensions. Every
// screen is rendered into the same Content rect, so the outer geometry does not
// depend on which screen is active.
func DefaultSizePolicy() SizePolicy {
	return SizePolicy{
		MinWidth:  84,
		MaxWidth:  100,
		MinHeight: 16,
		MaxHeight: 40,
	}
}

// Layout is the root-owned application layout. The root model owns the
// terminal dimensions, the shared frame and the header, and hands each active
// screen only its Body viewport plus the Content sub-rect so a screen never has
// to know about the outer application chrome or the content size policy.
type Layout struct {
	// TerminalWidth / TerminalHeight are the actual terminal dimensions.
	TerminalWidth  int
	TerminalHeight int

	// Header is the region the root chrome (title, tabs, subtitle) occupies.
	Header Rect

	// Body is the viewport handed to the active screen.
	Body Rect

	// Content is the stable inner region of the body derived from Body and the
	// content SizePolicy (width capped / height-clamped, centered within the
	// body). All screens lay their widgets out relative to Content so the
	// outer geometry does not change when switching between screens.
	Content Rect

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
// The Content rect is derived from the body port and the content SizePolicy.
func NewLayout(width, height int) Layout {
	return NewLayoutWithPolicy(width, height, DefaultSizePolicy())
}

// NewLayoutWithPolicy computes the application layout using an explicit content
// SizePolicy, so tests can exercise the bound and centering behavior.
func NewLayoutWithPolicy(width, height int, policy SizePolicy) Layout {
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
	l.Content = ContentRect(l.Body, policy)

	return l
}

// ContentRect computes the stable content region of a body across a size
// policy. The width is capped at MaxWidth, and the MinWidth floor is only
// honoured when the body can actually provide it (so a tiny body is never
// forced wider than it is); the height is clamped the same way. The result is
// centered within the body.
func ContentRect(body Rect, policy SizePolicy) Rect {
	w := bound(body.Width, policy.MinWidth, policy.MaxWidth)
	h := bound(body.Height, policy.MinHeight, policy.MaxHeight)
	// A floor must never push the content past what the body can supply.
	if w > body.Width {
		w = body.Width
	}
	if h > body.Height {
		h = body.Height
	}
	return Rect{
		X:      body.X + (body.Width-w)/2,
		Y:      body.Y,
		Width:  w,
		Height: h,
	}
}

// bound clamps v into [min, max]; zero min/max mean "no limit" on that side.
// The result never exceeds v's own magnitude on the min side unless v already
// meets the floor, so a tiny body is never forced wider than it is.
func bound(v, min, max int) int {
	if v < 1 {
		v = 1
	}
	if max > 0 && v > max {
		v = max
	}
	if min > 0 && v < min {
		v = min
	}
	return v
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

// ConstrainWidth wraps s so every logical line renders to exactly width columns
// (padding shorter lines and wrapping longer ones). The root uses it to render
// the header and body at a fixed Content width, so the framed total width is
// stable across screens and never stretches across a wide terminal.
func ConstrainWidth(s string, width int) string {
	if width < 1 {
		return s
	}
	return lipgloss.NewStyle().Width(width).Render(s)
}

// ConstrainHeight renders s to exactly height terminal rows at the given width:
// it wraps to width, pads shorter content with blank rows and clips overflow so
// the result is exactly height rows tall. Unlike ClipToHeight (which only caps
// overflow), this makes every screen occupy the stable Content height, so the
// framed outer geometry is identical no matter which screen is active.
func ConstrainHeight(s string, width, height int) string {
	if height < 1 {
		return ""
	}
	w := ConstrainWidth(s, width)
	lines := strings.Split(w, "\n")
	if len(lines) > height {
		// Reserve the final row for the clip marker; keep the first height-1.
		if height <= 1 {
			return "…"
		}
		lines = append(lines[:height-1], "…")
	} else {
		for len(lines) < height {
			lines = append(lines, "")
		}
	}
	return strings.Join(lines, "\n")
}

// ConstrainBlock centers a framed block horizontally within a width by padding
// the leading margin, leaving the block itself untouched.
func ConstrainBlock(s string, width int) string {
	if width < 1 {
		return s
	}
	return lipgloss.NewStyle().Width(width).Align(lipgloss.Center).Render(s)
}
