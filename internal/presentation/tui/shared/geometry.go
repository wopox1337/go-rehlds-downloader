package shared

const (
	// ComponentColWidth / ReleaseColWidth are the fixed widths of the
	// component table. They stay tight so the Status column (and its progress
	// bar) gets as much of the terminal width as possible.
	ComponentColWidth = 12
	ReleaseColWidth   = 14

	// StatusCellPadding is the horizontal padding added by the table cell
	// style (Padding(0, 1)), and StatusSpeedLen is the length of the longest
	// transfer-speed suffix (e.g. " · 100.0 MB/s") appended after the bar.
	StatusCellPadding = 2
	StatusSpeedLen    = 13

	// StatusColWidth is the fixed width of the Status column of the done
	// screen results table.
	StatusColWidth = 6

	// FrameChromeWidth is the horizontal space the frame style reserves around
	// its content: rounded border (1+1), padding (1+1) and margin (2+2).
	FrameChromeWidth = 8
)

// TableWidth returns the usable table width for a terminal of the given width,
// leaving room for the surrounding frame (border, padding and margin).
func TableWidth(width int) int {
	if width > FrameChromeWidth {
		return width - FrameChromeWidth
	}
	return 100
}

// StatusColumnWidth sizes the Status column to fill the remaining table width
// after the fixed Component and Release columns and the per-cell padding of
// all three columns, so the table fits the terminal without overflowing.
func StatusColumnWidth(width int) int {
	w := TableWidth(width) - ComponentColWidth - ReleaseColWidth - 3*StatusCellPadding
	if w < 20 {
		w = 20
	}
	return w
}

// StatusBarWidth sizes the per-row progress bar so the Status column can also
// show the transfer speed after the bar without truncating it. The bar's own
// percentage is part of the progress model width, so only the cell padding and
// the speed suffix have to be reserved here.
func StatusBarWidth(width int) int {
	w := StatusColumnWidth(width) - StatusCellPadding - StatusSpeedLen
	if w < 10 {
		w = 10
	}
	return w
}

// ProgressBarWidth sizes the overall download progress bar.
func ProgressBarWidth(width int) int {
	if w := width - 8; w >= 10 {
		return w
	}
	return 40
}
