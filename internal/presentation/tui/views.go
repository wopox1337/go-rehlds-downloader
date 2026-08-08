package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func (m model) View() string {
	if m.quitting {
		return ""
	}

	switch m.screen {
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

// headerView renders the shared chrome: title, step bar and subtitle.
func (m model) headerView() string {
	return lipgloss.JoinVertical(lipgloss.Left,
		m.titleBarView(),
		m.subtitleView(),
	)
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

	if m.resolving {
		b.WriteString(summaryBoxStyle.Render(m.confirmSummary(selected)))
		b.WriteString("\n\n")
		b.WriteString(mutedStyle.Render(m.spinner.View() + " Resolving latest versions..."))
		b.WriteString("\n\n")
		b.WriteString(m.helpView())
		return m.framed(b.String())
	}

	b.WriteString(summaryBoxStyle.Render(m.confirmSummary(selected)))
	b.WriteString("\n\n")

	if m.resolveErr != nil {
		b.WriteString(errBoxStyle.Render("✗ " + m.resolveErr.Error()))
		b.WriteString("\n\n")
		b.WriteString(mutedStyle.Render("Could not resolve versions — press esc to go back and retry"))
		b.WriteString("\n\n")
		b.WriteString(m.helpView())
		return m.framed(b.String())
	}

	b.WriteString(m.statusBarView())
	b.WriteString("\n\n")
	b.WriteString(m.helpView())

	return m.framed(b.String())
}

// confirmSummary lists the components that will be downloaded together with
// the resolved version tag of each release.
func (m model) confirmSummary(selected []entity.Component) string {
	var b strings.Builder
	for i, c := range selected {
		name := fmt.Sprintf("%-18s", c.Name)
		line := fmt.Sprintf("  %d. %s", i+1, selectedStyle.Render(name))
		if rel, ok := m.releases[c.ID]; ok {
			line += fmt.Sprintf("   %s", mutedStyle.Render(rel.TagName))
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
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

	return m.framed(b.String())
}

func (m model) doneView() string {
	var b strings.Builder

	b.WriteString(m.headerView())
	b.WriteString("\n\n")

	if m.err != nil {
		b.WriteString(errBoxStyle.Render("✗ " + m.err.Error()))
		b.WriteString("\n\n")
	}

	t := m.resultsTable()
	b.WriteString(t.View())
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

func (m model) resultsTable() table.Model {
	cols := []table.Column{
		{Title: "Status", Width: 6},
		{Title: "Component", Width: 18},
		{Title: "Release", Width: 16},
		{Title: "Saved to", Width: 28},
	}

	done := make(map[string]bool, len(m.results))
	rows := make([]table.Row, 0, len(m.lastComponents))
	for _, r := range m.results {
		done[r.Component.ID] = true
		rows = append(rows, table.Row{"✓ OK", r.Component.Name, r.Release.TagName, filepath.Base(r.SavedPath)})
	}
	for _, c := range m.lastComponents {
		if !done[c.ID] {
			rows = append(rows, table.Row{"✗ FAIL", c.Name, "-", "-"})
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
