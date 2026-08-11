package shared

import (
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
)

const (
	AccentLight  = "#FF8C00"
	AccentDark   = "#D05B00"
	SecondaryHex = "#FFA94D"
	ErrorHex     = "#FF6B6B"
	OkHex        = "#2ECC71"
)

var (
	Accent = lipgloss.AdaptiveColor{Light: AccentLight, Dark: AccentDark}

	TitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(Accent)

	SubtitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#6E6E6E", Dark: "#8B8B8B"})

	SelectedStyle = lipgloss.NewStyle().
			Foreground(Accent).
			Bold(true)

	ErrStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ErrorHex))

	OkStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color(OkHex)).
		Bold(true)

	FailStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ErrorHex)).
			Bold(true)

	MutedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#6E6E6E", Dark: "#8B8B8B"})

	AccentBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(Accent).
			Padding(0, 1)

	ErrBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(ErrorHex)).
			Foreground(lipgloss.Color(ErrorHex)).
			Padding(0, 1)

	StatusBarStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderTop(true).
			BorderBottom(false).
			BorderLeft(false).
			BorderRight(false).
			BorderForeground(lipgloss.AdaptiveColor{Light: "#D7D7D7", Dark: "#3A3A3A"}).
			Padding(0, 1)

	FrameStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(Accent).
			Padding(0, 1).
			Margin(1, 2)

	TabActiveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(Accent).
			Padding(0, 1)

	TabInactiveStyle = lipgloss.NewStyle().
				Foreground(lipgloss.AdaptiveColor{Light: "#6E6E6E", Dark: "#9A9A9A"}).
				Padding(0, 1)
)

// SelectionTableStyles returns styles for the component selection table.
func SelectionTableStyles() table.Styles {
	s := table.DefaultStyles()
	s.Header = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(Accent).
		BorderStyle(lipgloss.NormalBorder()).
		BorderBottom(true).
		BorderForeground(Accent).
		Padding(0, 1)
	s.Cell = lipgloss.NewStyle().Padding(0, 1)
	s.Selected = SelectedStyle
	return s
}

// ResultsTableStyles returns muted styles for the read-only results table.
func ResultsTableStyles() table.Styles {
	s := table.DefaultStyles()
	s.Header = lipgloss.NewStyle().
		Bold(true).
		Foreground(Accent).
		BorderStyle(lipgloss.NormalBorder()).
		BorderBottom(true).
		BorderForeground(Accent).
		Padding(0, 1)
	s.Cell = lipgloss.NewStyle().Padding(0, 1)
	s.Selected = lipgloss.NewStyle().Foreground(Accent)
	return s
}
