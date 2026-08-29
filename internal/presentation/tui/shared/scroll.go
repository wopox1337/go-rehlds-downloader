package shared

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// UnboundedRows is a visible-row budget used before a screen has received its
// content rect (e.g. direct model construction in tests): it makes the list
// effectively non-scrollable so every row renders, matching the legacy
// behavior until the real viewport arrives.
const UnboundedRows = 1 << 20

// Scroll tracks the vertical scroll offset of a read-only list within a fixed
// visible window. It is the shared primitive behind the scrollable lipgloss
// tables on the confirm, download and done screens; the interactive selection
// screen conveys the same information through the bubbles table widget. A zero
// Scroll shows the first rows; MoveDown reveals later rows only while the list
// actually overflows.
type Scroll struct {
	offset  int
	visible int
}

// NewScroll creates a scroll position with the given visible-row budget.
func NewScroll(visible int) Scroll {
	if visible < 1 {
		visible = 1
	}
	return Scroll{visible: visible}
}

// Visible returns the configured visible-row budget.
func (s Scroll) Visible() int {
	return s.visible
}

// Offset returns the index of the first visible row.
func (s Scroll) Offset() int {
	return s.offset
}

// Scrollable reports whether a list of total rows overflows the window and so
// can be scrolled.
func (s Scroll) Scrollable(total int) bool {
	return total > s.visible
}

// maxOffset returns the highest valid first-row index for a list of total
// rows, so the last visible row is the last row of the list.
func (s Scroll) maxOffset(total int) int {
	m := total - s.visible
	if m < 0 {
		m = 0
	}
	return m
}

// MoveUp scrolls toward the first row by one step and returns the updated
// position.
func (s Scroll) MoveUp() Scroll {
	if s.offset > 0 {
		s.offset--
	}
	return s
}

// MoveDown scrolls toward the last row by one step and returns the updated
// position. The offset is clamped so the window never slides past the end of a
// list that fits; for a fitting list it stays at zero.
func (s Scroll) MoveDown(total int) Scroll {
	s.offset = clamp(s.offset+1, 0, s.maxOffset(total))
	return s
}

// Window returns the inclusive [from, to) slice of a total-row list that the
// current position shows.
func (s Scroll) Window(total int) (from, to int) {
	from = clamp(s.offset, 0, s.maxOffset(total))
	to = from + s.visible
	if to > total {
		to = total
	}
	return from, to
}

// Hint returns the "▲ n above · ▼ n below" indicator for a list of total rows,
// or an empty string when nothing is hidden. It mirrors the selection screen's
// scroll hint so the three read-only screens communicate scrollability the
// same way.
func (s Scroll) Hint(total int) string {
	if !s.Scrollable(total) {
		return ""
	}
	from, to := s.Window(total)
	var parts []string
	if from > 0 {
		parts = append(parts, fmt.Sprintf("▲ %d above", from))
	}
	if below := total - to; below > 0 {
		parts = append(parts, fmt.Sprintf("▼ %d below", below))
	}
	if len(parts) == 0 {
		return ""
	}
	return MutedStyle.Render(strings.Join(parts, "  ·  "))
}

// WindowRows returns the (from, to) window of a row slice that the scroll
// position shows, so callers render only the visible slice of their table.
func (s Scroll) WindowRows(rows [][]string) [][]string {
	from, to := s.Window(len(rows))
	return rows[from:to]
}

// FitHeights sizes the visible window so a scrollable list stays within the
// enforced terminal height. heights holds the terminal-row height of each data
// row (already wrapping-aware); maxRows is the total height the list must fit
// into and outside counts the terminal rows of the surrounding chrome (table
// header plus the lines below). When the whole list fits, it is shown in full
// without a hint; otherwise one terminal row is reserved for the hint so it
// survives the root's height clamp instead of being replaced by the ellipsis.
func (s Scroll) FitHeights(heights []int, maxRows, outside int) Scroll {
	if len(heights) == 0 {
		return NewScroll(1)
	}
	s.offset = clamp(s.offset, 0, len(heights)-1)

	total := 0
	for _, h := range heights {
		total += h
	}
	if total <= maxRows-outside {
		// Everything fits: show all rows, no hint, not scrollable.
		s.visible = len(heights)
		s.offset = clamp(s.offset, 0, s.maxOffset(len(heights)))
		return s
	}

	// Scrollable: reserve a row for the hint and fit as many rows as possible
	// starting from the current offset.
	budget := maxRows - outside - 1
	if budget < 1 {
		budget = 1
	}
	visible := 0
	used := 0
	for i := s.offset; i < len(heights); i++ {
		h := heights[i]
		if used+h > budget {
			break
		}
		used += h
		visible++
	}
	if visible < 1 {
		visible = 1
	}
	s.visible = visible
	s.offset = clamp(s.offset, 0, s.maxOffset(len(heights)))
	return s
}

// RowRenderHeight returns the number of terminal rows a single logical line
// occupies when rendered at the given width, accounting for hard wrapping the
// same way the root's height clamp does (ceil(display_width/width), minimum
// one).
func RowRenderHeight(line string, width int) int {
	w := lipgloss.Width(line)
	if w <= 0 {
		return 1
	}
	rows := w / width
	if w%width != 0 {
		rows++
	}
	return rows
}

// RenderHeight returns the total terminal rows a multi-line string occupies at
// the given width, summing the wrapping-aware height of each line. Screens use
// it to measure the chrome around their scrollable tables.
func RenderHeight(s string, width int) int {
	if width < 1 {
		width = 1
	}
	total := 0
	for _, ln := range strings.Split(s, "\n") {
		// A fully empty body renders as one blank row.
		if ln == "" {
			total++
			continue
		}
		total += RowRenderHeight(ln, width)
	}
	if total < 1 {
		total = 1
	}
	return total
}

// clamp bounds v into [lo, hi].
func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
