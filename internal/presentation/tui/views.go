package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
)

func (m model) View() string {
	if m.quitting {
		return ""
	}

	switch m.screen {
	case screenSelect:
		return m.selectionView()
	case screenDownload:
		return m.downloadView()
	case screenDone:
		return m.doneView()
	}
	return ""
}

func (m model) selectionView() string {
	var b strings.Builder

	b.WriteString(m.titleView())
	b.WriteString("\n")
	b.WriteString(m.subtitleView())
	b.WriteString("\n\n")

	b.WriteString(m.table.View())
	b.WriteString("\n")

	status := fmt.Sprintf(
		" Output: %s   ·   %d/%d selected",
		m.outputPath,
		m.selectedCount(),
		len(m.components),
	)
	b.WriteString(statusBarStyle.Render(status))
	b.WriteString("\n\n")

	b.WriteString(m.helpView())
	return b.String()
}

func (m model) downloadView() string {
	var b strings.Builder

	b.WriteString(m.titleView())
	b.WriteString("\n")
	b.WriteString(m.subtitleView())
	b.WriteString("\n\n")

	doneCount := m.downloadsDoneCount()
	totalCount := len(m.downloads)
	b.WriteString(fmt.Sprintf("%d/%d complete", doneCount, totalCount))
	b.WriteString("\n")
	b.WriteString(m.overall.View())
	b.WriteString("\n\n")

	for _, id := range m.order {
		cp, ok := m.downloads[id]
		if !ok {
			continue
		}

		status := cp.status
		if cp.speed > 0 {
			status += fmt.Sprintf(" · %s/s", formatBytes(int64(cp.speed)))
		}

		name := selectedStyle.Render(fmt.Sprintf("%-22s", m.componentName(id)))
		line := lipgloss.JoinHorizontal(lipgloss.Left,
			m.componentMarker(cp)+" "+name,
			mutedStyle.Render(status),
		)

		b.WriteString(line)
		b.WriteString("\n")
		b.WriteString(cp.progress.View())
		b.WriteString("\n\n")
	}

	if m.cancelling {
		b.WriteString(mutedStyle.Render("Cancelling downloads..."))
	} else {
		b.WriteString(mutedStyle.Render("Press q/ctrl+c to cancel"))
	}

	return b.String()
}

func (m model) doneView() string {
	var b strings.Builder

	b.WriteString(m.titleView())
	b.WriteString("\n")
	b.WriteString(m.subtitleView())
	b.WriteString("\n\n")

	if m.err != nil {
		b.WriteString(errBoxStyle.Render("✗ " + m.err.Error()))
		b.WriteString("\n\n")
	}

	t := m.resultsTable()
	b.WriteString(t.View())
	b.WriteString("\n\n")

	b.WriteString(m.helpView())
	return b.String()
}

func (m model) resultsTable() table.Model {
	cols := []table.Column{
		{Title: "Status", Width: 10},
		{Title: "Component", Width: 22},
		{Title: "Release", Width: 24},
		{Title: "Saved to", Width: 36},
	}

	done := make(map[string]bool, len(m.results))
	rows := make([]table.Row, 0, len(m.lastComponents))
	for _, r := range m.results {
		done[r.Component.ID] = true
		rows = append(rows, table.Row{"✓ OK", r.Component.Name, r.Release.TagName, filepath.Base(r.SavedPath)})
	}
	for _, c := range m.lastComponents {
		if !done[c.ID] {
			rows = append(rows, table.Row{"✗ FAILED", c.Name, "-", "-"})
		}
	}

	t := table.New(
		table.WithColumns(cols),
		table.WithRows(rows),
		table.WithStyles(resultsTableStyles()),
	)
	// Height must cover the header (title + bottom border) plus all rows.
	t.SetHeight(len(rows) + 2)
	t.SetWidth(tableWidth(m.width))
	return t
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
