package shared

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ComponentTable renders the table shared by the confirm and download
// screens: each row is one selected component with its resolved release and a
// status cell. The rows are laid out with lipgloss instead of the bubbles
// table widget because the widget truncates cells with go-runewidth, which
// counts ANSI escape sequences as display width and shrinks the colored
// progress bar to a couple of characters; lipgloss measures ANSI escapes
// correctly.
func ComponentTable(width int, rows [][]string) string {
	widths := []int{ComponentColWidth, ReleaseColWidth, StatusColumnWidth(width)}
	titles := []string{"Component", "Release", "Status"}

	st := ResultsTableStyles()
	headerStyle := st.Header
	cellStyle := st.Cell

	var b strings.Builder

	cells := make([]string, 0, len(titles))
	for i, title := range titles {
		cells = append(cells, headerStyle.Width(widths[i]).Render(title))
	}
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cells...))
	b.WriteString("\n")

	for _, row := range rows {
		cells = cells[:0]
		for i, value := range row {
			cells = append(cells, cellStyle.Width(widths[i]).MaxWidth(widths[i]).Render(value))
		}
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cells...))
		b.WriteString("\n")
	}

	return b.String()
}

// ResultsTable renders the done-screen results table. Rows are laid out with
// lipgloss instead of the bubbles table widget because the widget's
// runewidth-based truncation miscounts ANSI escape sequences, which would
// chop the colored OK/FAIL status cells down to a few characters.
func ResultsTable(rows [][]string) string {
	widths := []int{StatusColWidth, 18, 16, 28}
	titles := []string{"Status", "Component", "Release", "Details"}

	st := ResultsTableStyles()
	headerStyle := st.Header
	cellStyle := st.Cell

	// The width is applied on a plain inner style first so the padded outer
	// header/cell styles never shrink the content box; applying it the other
	// way round would wrap the colored OK/FAIL cells.
	inner := lipgloss.NewStyle()

	var b strings.Builder

	cells := make([]string, 0, len(titles))
	for i, title := range titles {
		rendered := inner.Width(widths[i]).MaxWidth(widths[i]).Render(title)
		cells = append(cells, headerStyle.Render(rendered))
	}
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cells...))
	b.WriteString("\n")

	for _, row := range rows {
		cells = cells[:0]
		for i, value := range row {
			rendered := inner.Width(widths[i]).MaxWidth(widths[i]).Render(value)
			cells = append(cells, cellStyle.Render(rendered))
		}
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cells...))
		b.WriteString("\n")
	}

	return b.String()
}
