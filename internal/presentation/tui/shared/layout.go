package shared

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
