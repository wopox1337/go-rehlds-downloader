package tui

import (
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
)

const (
	accentLight  = "#6C5CE7"
	accentDark   = "#8A7CF0"
	secondaryHex = "#4AC9E3"
	successHex   = "#3DDC84"
	errorHex     = "#FF6B6B"
)

var (
	accent = lipgloss.AdaptiveColor{Light: accentLight, Dark: accentDark}

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(accent)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#6E6E6E", Dark: "#8B8B8B"})

	selectedStyle = lipgloss.NewStyle().
			Foreground(accent).
			Bold(true)

	successStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(successHex))

	errStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(errorHex))

	mutedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#6E6E6E", Dark: "#8B8B8B"})

	accentBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accent).
			Padding(0, 1)

	errBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(errorHex)).
			Foreground(lipgloss.Color(errorHex)).
			Padding(0, 1)

	statusBarStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderTop(true).
			BorderBottom(false).
			BorderLeft(false).
			BorderRight(false).
			BorderForeground(lipgloss.AdaptiveColor{Light: "#D7D7D7", Dark: "#3A3A3A"}).
			Padding(0, 1)

	frameStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accent).
			Padding(0, 1)

	tabActiveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(accent).
			Padding(0, 2)

	tabInactiveStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#6E6E6E", Dark: "#9A9A9A"}).
			Padding(0, 2)

	summaryBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.AdaptiveColor{Light: "#D7D7D7", Dark: "#3A3A3A"}).
			Padding(0, 1)
)

// selectionTableStyles returns styles for the component selection table.
func selectionTableStyles() table.Styles {
	s := table.DefaultStyles()
	s.Header = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(accent).
		BorderStyle(lipgloss.NormalBorder()).
		BorderBottom(true).
		BorderForeground(accent).
		Padding(0, 1)
	s.Cell = lipgloss.NewStyle().Padding(0, 1)
	s.Selected = selectedStyle
	return s
}

// resultsTableStyles returns muted styles for the read-only results table.
func resultsTableStyles() table.Styles {
	s := table.DefaultStyles()
	s.Header = lipgloss.NewStyle().
		Bold(true).
		Foreground(accent).
		BorderStyle(lipgloss.NormalBorder()).
		BorderBottom(true).
		BorderForeground(accent).
		Padding(0, 1)
	s.Cell = lipgloss.NewStyle().Padding(0, 1)
	s.Selected = lipgloss.NewStyle().Foreground(accent)
	return s
}
