package shared

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// TableHeaderRows is the terminal-row count of the two-line header (column
// titles plus the underline border) shared by ComponentTable and ResultsTable.
// Screens subtract it from the content budget when sizing their scroll window.
const TableHeaderRows = 2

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
		b.WriteString(componentRowString(row, widths, cellStyle))
		b.WriteString("\n")
	}

	return b.String()
}

// componentRowString renders one component-table data row exactly as
// ComponentTable does, so its height can be measured in ComponentRowHeights.
func componentRowString(row []string, widths []int, cellStyle lipgloss.Style) string {
	cells := make([]string, 0, len(row))
	for i, value := range row {
		cells = append(cells, cellStyle.Width(widths[i]).MaxWidth(widths[i]).Render(value))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, cells...)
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
		b.WriteString(resultsRowString(row, widths, cellStyle))
		b.WriteString("\n")
	}

	return b.String()
}

// resultsRowString renders one results-table data row exactly as ResultsTable
// does, so its height can be measured in ResultsRowHeights.
func resultsRowString(row []string, widths []int, cellStyle lipgloss.Style) string {
	inner := lipgloss.NewStyle()
	cells := make([]string, 0, len(row))
	for i, value := range row {
		rendered := inner.Width(widths[i]).MaxWidth(widths[i]).Render(value)
		cells = append(cells, cellStyle.Render(rendered))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, cells...)
}

// ComponentRowHeights returns the terminal-row height of each component-table
// data row, measured by rendering the row exactly as ComponentTable does. An
// over-long cell wraps against its fixed column and the row is as tall as its
// tallest cell. Screens use this to size their scroll window so the whole
// screen fits the enforced content height.
func ComponentRowHeights(rows [][]string, width int) []int {
	widths := []int{ComponentColWidth, ReleaseColWidth, StatusColumnWidth(width)}
	cellStyle := ResultsTableStyles().Cell
	out := make([]int, len(rows))
	for i, row := range rows {
		out[i] = lipgloss.Height(componentRowString(row, widths, cellStyle))
	}
	return out
}

// ResultsRowHeights returns the terminal-row height of each results-table data
// row, measured by rendering the row exactly as ResultsTable does (see
// ComponentRowHeights).
func ResultsRowHeights(rows [][]string) []int {
	widths := []int{StatusColWidth, 18, 16, 28}
	cellStyle := ResultsTableStyles().Cell
	out := make([]int, len(rows))
	for i, row := range rows {
		out[i] = lipgloss.Height(resultsRowString(row, widths, cellStyle))
	}
	return out
}
