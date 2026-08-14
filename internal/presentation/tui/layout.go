package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
)

const (
	// Fixed layout dimensions for consistent rendering
	headerHeight = 4 // title + tabs + subtitle + spacing
	footerHeight = 3 // status/help area + spacing
	frameBorder  = 2 // top and bottom borders
)

// Layout defines the fixed structure for all screens
type Layout struct {
	width  int
	height int
}

// NewLayout creates a layout with the given terminal dimensions
func NewLayout(width, height int) Layout {
	return Layout{width: width, height: height}
}

// BodyHeight returns the available height for screen content
func (l Layout) BodyHeight() int {
	return l.height - headerHeight - footerHeight - frameBorder
}

// BodyWidth returns the available width for screen content
func (l Layout) BodyWidth() int {
	if l.width > shared.FrameChromeWidth {
		return l.width - shared.FrameChromeWidth
	}
	return 100
}

// Frame wraps content in the application frame
func (l Layout) Frame(content string) string {
	return shared.FrameStyle.Render(content)
}

// Header renders the application header with title and step indicator
func (l Layout) Header(title string, currentStep int) string {
	var b strings.Builder
	b.WriteString(shared.TitleStyle.Render(title))
	b.WriteString("\n")
	b.WriteString(l.tabsView(currentStep))
	b.WriteString("\n")
	b.WriteString(l.subtitleView(currentStep))
	return b.String()
}

// Footer renders a consistent footer area
func (l Layout) Footer(status string, help string) string {
	var b strings.Builder
	if status != "" {
		b.WriteString(shared.StatusBarStyle.Render(status))
		b.WriteString("\n\n")
	}
	if help != "" {
		b.WriteString(help)
	}
	return b.String()
}

// Compose assembles the final view from header, body and footer
func (l Layout) Compose(header string, body string, footer string) string {
	var b strings.Builder
	b.WriteString(header)
	b.WriteString("\n\n")
	b.WriteString(body)
	if footer != "" {
		b.WriteString("\n\n")
		b.WriteString(footer)
	}
	return b.String()
}

// tabsView renders the step bar; the current step is highlighted.
func (l Layout) tabsView(currentStep int) string {
	steps := []struct {
		num    string
		label  string
		active bool
	}{
		{"0", "Intro", currentStep == 0},
		{"1", "OS", currentStep == 1},
		{"2", "Select", currentStep == 2},
		{"3", "Confirm", currentStep == 3},
		{"4", "Download", currentStep == 4},
		{"5", "Done", currentStep == 5},
	}

	cells := make([]string, 0, len(steps))
	for i, s := range steps {
		style := shared.TabInactiveStyle
		if s.active {
			style = shared.TabActiveStyle
		}
		// The tab cells carry their own horizontal padding via the tab
		// styles, so the label itself stays compact to keep all six steps
		// within the fixed minTerminalWidth-column layout.
		label := fmt.Sprintf("%s · %s", s.num, s.label)
		// Append triangle only for non-final steps so the last "Done"
		// item doesn't render a trailing glyph.
		if i < len(steps)-1 {
			arrow := "❯"
			cells = append(cells, style.Render(label+arrow))
		} else {
			cells = append(cells, style.Render(label))
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, cells...)
}

// subtitleView returns the subtitle for the current step
func (l Layout) subtitleView(step int) string {
	switch step {
	case 0:
		return shared.SubtitleStyle.Render("Welcome")
	case 1:
		return shared.SubtitleStyle.Render("Select target OS")
	case 2:
		return shared.SubtitleStyle.Render("Select components")
	case 3:
		return shared.SubtitleStyle.Render("Confirm versions")
	case 4:
		return shared.SubtitleStyle.Render("Downloading...")
	default:
		return shared.SubtitleStyle.Render("Done")
	}
}
