package shared

import (
	"strings"
	"testing"
)

func TestScrollNotScrollableWhenFits(t *testing.T) {
	s := NewScroll(3)
	if s.Scrollable(2) {
		t.Error("a list shorter than the window should not be scrollable")
	}
	if got := s.Hint(2); got != "" {
		t.Errorf("Hint for a fitting list = %q, want empty", got)
	}
}

func TestScrollWindow(t *testing.T) {
	s := NewScroll(3)
	from, to := s.Window(5)
	if from != 0 || to != 3 {
		t.Errorf("initial Window(5) = (%d,%d), want (0,3)", from, to)
	}

	s = s.MoveDown(5)
	from, to = s.Window(5)
	if from != 1 || to != 4 {
		t.Errorf("Window after MoveDown = (%d,%d), want (1,4)", from, to)
	}

	// Repeated MoveDown clamps at the last possible window (a window of 3 over
	// 5 rows can start at index 2 at the earliest visible last row).
	s = s.MoveDown(5).MoveDown(5)
	from, to = s.Window(5)
	if from != 2 || to != 5 {
		t.Errorf("clamped Window = (%d,%d), want (2,5)", from, to)
	}

	// MoveUp returns toward the top.
	s = s.MoveUp()
	if got := s.Offset(); got != 1 {
		t.Errorf("Offset after MoveUp = %d, want 1", got)
	}

	// MoveUp clamps at zero.
	s = s.MoveUp().MoveUp().MoveUp()
	if got := s.Offset(); got != 0 {
		t.Errorf("Offset after repeated MoveUp = %d, want 0", got)
	}
}

func TestScrollMoveDownClampsToFit(t *testing.T) {
	// A list that exactly fits must not scroll at all.
	s := NewScroll(3)
	s = s.MoveDown(3)
	if got := s.Offset(); got != 0 {
		t.Errorf("Offset for a fitting list = %d, want 0", got)
	}
}

func TestScrollWindowRows(t *testing.T) {
	rows := [][]string{{"a"}, {"b"}, {"c"}, {"d"}}
	s := NewScroll(2).MoveDown(4)
	got := s.WindowRows(rows)
	if len(got) != 2 || got[0][0] != "b" || got[1][0] != "c" {
		t.Errorf("WindowRows = %v, want [b c]", got)
	}
}

func TestScrollHintCounts(t *testing.T) {
	s := NewScroll(2)
	hint := s.Hint(5)
	if hint == "" {
		t.Fatal("Hint(5) should be non-empty for a scrollable list")
	}
	if !strings.Contains(hint, "▼ 3 below") {
		t.Errorf("Hint(5) at top = %q, want '▼ 3 below'", hint)
	}

	s = s.MoveDown(5).MoveDown(5).MoveDown(5)
	hint = s.Hint(5)
	if !strings.Contains(hint, "▲ 3 above") {
		t.Errorf("Hint(5) at bottom = %q, want '▲ 3 above'", hint)
	}

	// Mid-window shows both counts.
	s = s.MoveUp()
	hint = s.Hint(5)
	if !strings.Contains(hint, "▲ 2 above") || !strings.Contains(hint, "▼ 1 below") {
		t.Errorf("mid Hint = %q, want both above and below", hint)
	}
}

func TestScrollFitHeightsEverythingFits(t *testing.T) {
	// 3 single-line rows fit within 8 rows of budget minus 5 rows of chrome
	// (3 + hint reservation is not needed when nothing is hidden).
	s := NewScroll(1).FitHeights([]int{1, 1, 1}, 8, 5)
	if s.Scrollable(3) {
		t.Errorf("3 rows in a 3-row window should not be scrollable")
	}
	if s.Visible() != 3 {
		t.Errorf("Visible = %d, want 3 (all rows shown)", s.Visible())
	}
	if got := s.Hint(3); got != "" {
		t.Errorf("Hint = %q, want empty when everything fits", got)
	}
}

func TestScrollFitHeightsHintReserved(t *testing.T) {
	// 9 single-line rows with 6 rows of chrome and a 12-row limit: up to 5 row
	// rows fit (12-6-1 reserved for the hint = 5).
	s := NewScroll(1).FitHeights([]int{1, 1, 1, 1, 1, 1, 1, 1, 1}, 12, 6)
	if got := s.Visible(); got != 5 {
		t.Errorf("Visible = %d, want 5", got)
	}
	if !strings.Contains(s.Hint(9), "▼ 4 below") {
		t.Errorf("Hint = %q, want '▼ 4 below'", s.Hint(9))
	}
}

func TestScrollFitHeightsTallRow(t *testing.T) {
	// The 2-row-tall middle row consumes two rows of budget: total 5 > 12-8,
	// budget = 12-8-1 (hint) = 3, so rows 1+2 (1+2 rows) fit but the third row
	// (1 more) would exceed it.
	s := NewScroll(1).FitHeights([]int{1, 2, 1, 1}, 12, 8)
	if s.Visible() != 2 {
		t.Errorf("Visible = %d, want 2", s.Visible())
	}
	if from, to := s.Window(4); from != 0 || to != 2 {
		t.Errorf("Window(4) = (%d,%d), want (0,2)", from, to)
	}
	if !s.Scrollable(4) {
		t.Errorf("4 rows over a 2-row window should be scrollable")
	}
}

func TestScrollFitHeightsTallTallest(t *testing.T) {
	// A single row taller than the whole budget still gets at least one row.
	s := NewScroll(1).FitHeights([]int{10}, 12, 6)
	if got := s.Visible(); got != 1 {
		t.Errorf("Visible = %d, want 1", got)
	}
}
