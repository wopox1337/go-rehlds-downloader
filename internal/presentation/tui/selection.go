package tui

import (
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func newSelectionTable(components []entity.Component, selected map[int]bool) table.Model {
	cols := []table.Column{
		{Title: "Sel", Width: 6},
		{Title: "Component", Width: 26},
	}

	t := table.New(
		table.WithColumns(cols),
		table.WithStyles(selectionTableStyles()),
	)
	t.SetRows(selectionRows(components, selected))
	t.SetWidth(tableWidth(0))
	return t
}

func selectionRows(components []entity.Component, selected map[int]bool) []table.Row {
	rows := make([]table.Row, 0, len(components))
	for i, c := range components {
		mark := uncheckedMark
		if selected[i] {
			mark = checkedMark
		}
		rows = append(rows, table.Row{mark, c.Name})
	}
	return rows
}

const (
	// Use compact Unicode circle markers for clearer visibility in terminals
	// Filled circle for selected, hollow circle for unselected.
	checkedMark   = "●"
	uncheckedMark = "○"
)

// refreshSelectionRows rebuilds the table rows so the selection markers stay
// in sync with the current selection state.
func (m *model) refreshSelectionRows() {
	m.table.SetRows(selectionRows(m.components, m.selected))
}

func tableWidth(width int) int {
	if width > 4 {
		return width - 4
	}
	return 100
}

// selectionTableTop returns the terminal Y of the table header line, assuming
// the app renders from the top of the alternate screen. The header block is
// the frame border, title bar, subtitle, and one blank line, then the table.
func (m model) selectionTableTop() int {
	// Reserve an extra top line to account for the frame's rounded border
	// which may occupy a visual row in some terminals; this prevents the
	// top border from being clipped on small (20-line) terminals.
	return 2 + lipgloss.Height(m.titleBarView()) + lipgloss.Height(m.subtitleView()) + 1
}

// selectionVisibleRows computes how many component rows the table can display
// for the current window size, independent of the table widget itself. One
// line below the table is always reserved for the scroll hint.
func (m model) selectionVisibleRows() int {
	above := m.selectionTableTop()
	below := 2 + // blank + status bar border
		lipgloss.Height(m.statusBarView()) +
		1 + // blank
		lipgloss.Height(m.helpView()) +
		1 // scroll hint line
	h := m.height - above - below
	if h < 3 {
		h = 3
	}
	return h - 2 // minus the two header lines (title + bottom border)
}

// selectionTableHeight returns the number of lines the selection table may
// occupy so that it scrolls instead of overflowing on small windows.
func (m model) selectionTableHeight() int {
	return m.selectionVisibleRows() + 2
}

// selectionScrollable reports whether the component list is longer than the
// table can show at once.
func (m model) selectionScrollable() bool {
	return len(m.components) > m.selectionVisibleRows()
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

func (m *model) toggleAt(i int) {
	m.selected[i] = !m.selected[i]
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
