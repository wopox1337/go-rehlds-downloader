package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
)

const (
	// componentColWidth / releaseColWidth are the fixed widths of the
	// component table. They stay tight so the Status column (and its progress
	// bar) gets as much of the terminal width as possible.
	componentColWidth = 12
	releaseColWidth   = 14

	// statusCellPadding is the horizontal padding added by the table cell
	// style (Padding(0, 1)), and statusSpeedLen is the length of the longest
	// transfer-speed suffix (e.g. " · 100.0 MB/s") appended after the bar.
	statusCellPadding = 2
	statusSpeedLen    = 13

	// statusColWidth is the fixed width of the Status column of the done
	// screen results table.
	statusColWidth = 6
)

func (m model) View() string {
	if m.quitting {
		return ""
	}

	if m.terminalTooSmall {
		return m.sizeWarningView()
	}

	switch m.screen {
	case screenWelcome:
		return m.introView()
	case screenSelect:
		return m.selectionView()
	case screenConfirm:
		return m.confirmView()
	case screenDownload:
		return m.downloadView()
	case screenDone:
		return m.doneView()
	}
	return ""
}

// framed wraps a screen body in the shared rounded border so every step of the
// flow looks like one application.
func (m model) framed(body string) string {
	return frameStyle.Render(body)
}

func (m model) sizeWarningView() string {
	var body strings.Builder
	body.WriteString(titleStyle.Render("Terminal too small"))
	body.WriteString("\n\n")
	body.WriteString(mutedStyle.Render("This interface is optimized for a larger terminal."))
	body.WriteString("\n\n")
	body.WriteString(accentBoxStyle.Render(fmt.Sprintf("Please resize your terminal to at least %dx%d", minTerminalWidth, minTerminalHeight)))
	body.WriteString("\n")
	body.WriteString(mutedStyle.Render(fmt.Sprintf("Current size: %dx%d", m.width, m.height)))
	body.WriteString("\n\n")
	body.WriteString(mutedStyle.Render("Increase the window and the app will continue automatically."))
	return m.framed(body.String())
}

// headerView renders the shared chrome: title, step bar and subtitle.
func (m model) headerView() string {
	return lipgloss.JoinVertical(lipgloss.Left,
		m.titleBarView(),
		m.subtitleView(),
	)
}

func (m model) introView() string {
	var b strings.Builder

	b.WriteString(m.headerView())
	b.WriteString("\n")
	b.WriteString("\n")
	b.WriteString(titleStyle.Render("  What this tool does"))
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render("Download the latest ReHLDS ecosystem binaries from GitHub releases."))
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render("Choose components, confirm exact versions, then start the download."))
	b.WriteString("\n")
	b.WriteString("\n")
	b.WriteString(titleStyle.Render("  How to use it"))
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render("- Use ↑/↓ or k/j to move."))
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render("- Press space to select a component."))
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render("- Press Enter to continue."))
	b.WriteString("\n\n")
	b.WriteString(accentBoxStyle.Render("Press Enter to get started or q to quit"))
	b.WriteString("\n\n")
	b.WriteString(m.helpView())

	return m.framed(b.String())
}

func (m model) selectionView() string {
	var b strings.Builder

	b.WriteString(m.headerView())
	b.WriteString("\n\n")
	b.WriteString(m.table.View())
	b.WriteString("\n")
	if hint := m.scrollHint(); hint != "" {
		b.WriteString(hint)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(m.statusBarView())
	b.WriteString("\n\n")
	b.WriteString(m.helpView())

	return m.framed(b.String())
}

func (m model) confirmView() string {
	var b strings.Builder

	b.WriteString(m.headerView())
	b.WriteString("\n\n")

	selected := m.selectedComponents()
	if len(selected) == 0 {
		b.WriteString(mutedStyle.Render("Nothing selected — go back and pick at least one component."))
		b.WriteString("\n\n")
		b.WriteString(m.helpView())
		return m.framed(b.String())
	}

	b.WriteString(m.componentListView())
	b.WriteString("\n\n")

	if m.resolveErr != nil {
		b.WriteString(errBoxStyle.Render("✗ " + m.resolveErr.Error()))
		b.WriteString("\n\n")
		b.WriteString(mutedStyle.Render("Could not resolve versions — press esc to go back and retry"))
		b.WriteString("\n\n")
		b.WriteString(m.helpView())
		return m.framed(b.String())
	}

	if m.resolving {
		b.WriteString(mutedStyle.Render(m.spinner.View() + " Resolving latest versions..."))
		b.WriteString("\n\n")
	}

	b.WriteString(m.statusBarView())
	b.WriteString("\n\n")
	b.WriteString(m.helpView())

	return m.framed(b.String())
}

func (m model) downloadView() string {
	var b strings.Builder

	b.WriteString(m.headerView())
	b.WriteString("\n\n")

	doneCount := m.downloadsDoneCount()
	totalCount := len(m.downloads)
	b.WriteString(fmt.Sprintf("%d/%d complete", doneCount, totalCount))
	b.WriteString("\n")
	b.WriteString(m.overall.View())
	b.WriteString("\n\n")

	b.WriteString(m.componentListView())
	b.WriteString("\n\n")

	if m.cancelling {
		b.WriteString(mutedStyle.Render("Cancelling downloads..."))
	} else {
		b.WriteString(mutedStyle.Render("Press q/ctrl+c to cancel"))
	}

	return m.framed(b.String())
}

// componentListView renders the table shared by the confirm and download
// steps: each row is one selected component with its resolved release and a
// live status cell (resolution state on confirm, progress on download). The
// rows are laid out with lipgloss instead of the bubbles table widget because
// the widget truncates cells with go-runewidth, which counts ANSI escape
// sequences as display width and shrinks the colored progress bar to a couple
// of characters; lipgloss measures ANSI escapes correctly.
func (m model) componentListView() string {
	widths := []int{componentColWidth, releaseColWidth, m.statusColumnWidth()}
	titles := []string{"Component", "Release", "Status"}

	st := resultsTableStyles()
	headerStyle := st.Header
	cellStyle := st.Cell

	var b strings.Builder

	cells := make([]string, 0, len(titles))
	for i, title := range titles {
		cells = append(cells, headerStyle.Width(widths[i]).Render(title))
	}
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cells...))
	b.WriteString("\n")

	for _, row := range m.componentRows() {
		cells = cells[:0]
		for i, value := range row {
			cells = append(cells, cellStyle.Width(widths[i]).MaxWidth(widths[i]).Render(value))
		}
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cells...))
		b.WriteString("\n")
	}

	return b.String()
}

func (m model) componentRows() []table.Row {
	var rows []table.Row
	switch m.screen {
	case screenDownload:
		for _, id := range m.order {
			cp, ok := m.downloads[id]
			if !ok {
				continue
			}
			status := m.downloadStatus(cp)
			rows = append(rows, table.Row{
				m.componentName(id),
				m.releaseTag(id),
				status,
			})
		}
	default:
		for _, c := range m.selectedComponents() {
			status := mutedStyle.Render("Ready")
			if m.resolving {
				status = m.spinner.View() + " Resolving..."
			}
			rows = append(rows, table.Row{
				c.Name,
				m.releaseTag(c.ID),
				status,
			})
		}
	}
	return rows
}

func (m model) releaseTag(id string) string {
	if rel, ok := m.releases[id]; ok {
		return rel.TagName
	}
	return "-"
}

func (m model) downloadStatus(cp *componentProgress) string {
	if cp.status != "" {
		return cp.status
	}
	status := cp.progress.View()
	if cp.speed > 0 {
		status += fmt.Sprintf(" · %s/s", formatBytes(int64(cp.speed)))
	}
	return status
}

// statusColumnWidth sizes the Status column to fill the remaining table width
// after the fixed Component and Release columns and the per-cell padding of
// all three columns, so the table fits the terminal without overflowing.
func (m model) statusColumnWidth() int {
	w := tableWidth(m.width) - componentColWidth - releaseColWidth - 3*statusCellPadding
	if w < 20 {
		w = 20
	}
	return w
}

// statusBarWidth sizes the per-row progress bar so the Status column can also
// show the transfer speed after the bar without truncating it. The bar's own
// percentage is part of the progress model width, so only the cell padding and
// the speed suffix have to be reserved here.
func (m model) statusBarWidth() int {
	w := m.statusColumnWidth() - statusCellPadding - statusSpeedLen
	if w < 10 {
		w = 10
	}
	return w
}

func (m model) doneView() string {
	var b strings.Builder

	b.WriteString(m.headerView())
	b.WriteString("\n\n")

	if m.downloadedBytes > 0 {
		b.WriteString(lipgloss.NewStyle().Bold(true).Render(
			fmt.Sprintf("Downloaded %s in %s", formatBytes(m.downloadedBytes), formatDuration(m.downloadDuration)),
		))
		b.WriteString("\n\n")
	}

	t := m.resultsTable()
	b.WriteString(t)
	b.WriteString("\n\n")

	b.WriteString(mutedStyle.Render("Press any key to exit"))
	return m.framed(b.String())
}

// statusBarView shows the current selection count.
func (m model) statusBarView() string {
	return statusBarStyle.Render(fmt.Sprintf(
		" %d/%d selected",
		m.selectedCount(),
		len(m.components),
	))
}

// resultsTable renders the done-screen table. Rows are laid out with lipgloss
// instead of the bubbles table widget because the widget's runewidth-based
// truncation miscounts ANSI escape sequences, which would chop the colored
// OK/FAIL status cells down to a few characters.
func (m model) resultsTable() string {
	widths := []int{statusColWidth, 18, 16, 28}
	titles := []string{"Status", "Component", "Release", "Details"}

	st := resultsTableStyles()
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

	for _, row := range m.resultsRows() {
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

// resultsRows builds the done-screen rows, coloring the status cell green for
// OK and red for FAIL.
func (m model) resultsRows() []table.Row {
	byID := make(map[string]download.Result, len(m.results))
	for _, r := range m.results {
		byID[r.Component.ID] = r
	}

	rows := make([]table.Row, 0, len(m.lastComponents))
	for _, c := range m.lastComponents {
		r, ok := byID[c.ID]
		switch {
		case ok && r.Err == nil:
			rows = append(rows, table.Row{okStyle.Render("✓ OK"), c.Name, r.Release.TagName, filepath.Base(r.SavedPath)})
		case ok:
			release := r.Release.TagName
			if release == "" {
				release = "-"
			}
			rows = append(rows, table.Row{failStyle.Render("✗ FAIL"), c.Name, release, r.Err.Error()})
		default:
			rows = append(rows, table.Row{failStyle.Render("✗ FAIL"), c.Name, "-", "-"})
		}
	}
	return rows
}

// scrollHint returns a hint that the component list overflows the visible
// area and can be scrolled, with an arrow pointing at the hidden rows.
func (m model) scrollHint() string {
	if !m.selectionScrollable() {
		return ""
	}
	total := len(m.components)
	cursor := m.table.Cursor()
	above := cursor
	below := total - 1 - cursor

	var parts []string
	if above > 0 {
		parts = append(parts, fmt.Sprintf("▲ %d above", above))
	}
	if below > 0 {
		parts = append(parts, fmt.Sprintf("▼ %d below", below))
	}
	if len(parts) == 0 {
		return ""
	}
	return mutedStyle.Render(strings.Join(parts, "  ·  "))
}

func (m model) selectedCount() int {
	n := 0
	for i := range m.components {
		if m.selected[i] {
			n++
		}
	}
	return n
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func formatDuration(d time.Duration) string {
	seconds := d.Seconds()
	if seconds < 1 {
		return fmt.Sprintf("%.2fs", seconds)
	}
	return fmt.Sprintf("%.1fs", seconds)
}
