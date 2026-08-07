package tui

import (
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func newSelectionTable(components []entity.Component, selected map[int]bool, outputPath string) table.Model {
	cols := []table.Column{
		{Title: "Sel", Width: 6},
		{Title: "Component", Width: 20},
		{Title: "Repository", Width: 30},
		{Title: "Output", Width: 40},
	}

	t := table.New(
		table.WithColumns(cols),
		table.WithStyles(selectionTableStyles()),
	)
	t.SetRows(selectionRows(components, selected, outputPath))
	// Height must cover the header (title + bottom border) plus all rows.
	t.SetHeight(len(components) + 2)
	t.SetWidth(tableWidth(0))
	return t
}

func selectionRows(components []entity.Component, selected map[int]bool, outputPath string) []table.Row {
	rows := make([]table.Row, 0, len(components))
	for i, c := range components {
		mark := "○"
		if selected[i] {
			mark = "●"
		}
		rows = append(rows, table.Row{mark, c.Name, c.GitHubRepo, outputPath})
	}
	return rows
}

// refreshSelectionRows rebuilds the table rows so the selection markers stay
// in sync with the current selection state.
func (m *model) refreshSelectionRows() {
	m.table.SetRows(selectionRows(m.components, m.selected, m.outputPath))
}

func tableWidth(width int) int {
	if width > 4 {
		return width - 4
	}
	return 100
}

// updateMouse routes mouse events; on the selection screen the cursor follows
// the pointer and a left click toggles the hovered row.
func (m model) updateMouse(msg tea.MouseEvent) (tea.Model, tea.Cmd) {
	switch m.screen {
	case screenSelect:
		switch msg.Type {
		case tea.MouseWheelUp:
			m.table.MoveUp(1)
		case tea.MouseWheelDown:
			m.table.MoveDown(1)
		case tea.MouseMotion:
			if row := m.rowAt(msg.Y); row >= 0 && row < len(m.components) {
				m.table.SetCursor(row)
			}
		case tea.MouseLeft:
			if msg.Action == tea.MouseActionPress {
				if row := m.rowAt(msg.Y); row >= 0 && row < len(m.components) {
					m.table.SetCursor(row)
					m.toggleAt(row)
				}
			}
		}
	case screenDone:
		if msg.Type == tea.MouseLeft && msg.Action == tea.MouseActionPress {
			return m, tea.Quit
		}
	}
	return m, nil
}

// rowAt converts a terminal Y coordinate into a table row index. The table
// header renders as two lines (title + bottom border), so the first data row
// sits two lines below the header line.
func (m model) rowAt(y int) int {
	return y - m.selectionTableTop() - 2
}

// selectionTableTop returns the terminal Y of the table header line, assuming
// the app renders from the top of the alternate screen. The header block is
// title, subtitle, one blank line, then the table.
func (m model) selectionTableTop() int {
	prefix := m.titleView() + "\n" + m.subtitleView()
	return lipgloss.Height(prefix) + 1
}

func (m *model) toggleAt(i int) {
	m.selected[i] = !m.selected[i]
	m.refreshSelectionRows()
}

func (m *model) selectAll() {
	for i := range m.components {
		m.selected[i] = true
	}
	m.refreshSelectionRows()
}

func (m *model) deselectAll() {
	for i := range m.components {
		m.selected[i] = false
	}
	m.refreshSelectionRows()
}

// selectedComponents returns the selected components with the output path set.
func (m model) selectedComponents() []entity.Component {
	out := make([]entity.Component, 0, len(m.components))
	for i, c := range m.components {
		if m.selected[i] {
			comp := c
			comp.DownloadPath = m.outputPath
			out = append(out, comp)
		}
	}
	return out
}
