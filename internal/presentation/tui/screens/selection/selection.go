package selection

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
)

const (
	// Use compact Unicode circle markers for clearer visibility in terminals.
	// Filled circle for selected, hollow circle for unselected.
	checkedMark   = "●"
	uncheckedMark = "○"
)

// Model is the component selection screen: a table of every catalog component
// with a toggleable selection marker.
type Model struct {
	components          []entity.Component
	selected            map[int]bool
	versionRequirements map[string]string // componentID → pinned version, empty = latest

	disabledReasons map[int]string
	allowEmpty      bool
	targetLabel     string

	table    table.Model
	help     help.Model
	showHelp bool

	// viewport is the root-owned body region this screen renders into, and
	// content is the stable inner region it lays its widgets out within.
	viewport shared.Rect
	content  shared.Rect
}

func New(components []entity.Component, selected map[int]bool, versionRequirements map[string]string) Model {
	if selected == nil {
		selected = make(map[int]bool, len(components))
	}
	if versionRequirements == nil {
		versionRequirements = make(map[string]string)
	}
	m := Model{
		components:          components,
		selected:            selected,
		versionRequirements: versionRequirements,
		table:               newSelectionTable(components, selected, versionRequirements),
		help:                help.New(),
	}
	return m
}

// WithTarget enables compatibility UI for a server selected in the wizard.
func (m Model) WithTarget(label string, reasons map[int]string, allowEmpty bool) Model {
	m.targetLabel, m.disabledReasons, m.allowEmpty = label, reasons, allowEmpty
	return m.refreshSelectionRows()
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case shared.ViewportMsg:
		m.viewport = msg.Viewport
		m.content = msg.Content
		m.help.Width = m.content.Width
		m.table.SetWidth(m.content.Width)
		m.table.SetHeight(m.selectionTableHeight())
	case tea.MouseMsg:
		return m.updateMouse(msg)
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, shared.Keys.Quit):
			return m, shared.Quit()
		case key.Matches(msg, shared.Keys.Back):
			return m, func() tea.Msg {
				return shared.BackToOSMsg{
					Components:          m.components,
					Selected:            m.selected,
					VersionRequirements: m.versionRequirements,
				}
			}
		case key.Matches(msg, shared.Keys.Up):
			m.table.MoveUp(1)
		case key.Matches(msg, shared.Keys.Down):
			m.table.MoveDown(1)
		case key.Matches(msg, shared.Keys.Toggle):
			return m.toggleAt(m.table.Cursor()), nil
		case key.Matches(msg, shared.Keys.SelectAll):
			return m.selectAll(), nil
		case key.Matches(msg, shared.Keys.DeselectAll):
			return m.deselectAll(), nil
		case key.Matches(msg, shared.Keys.Versions):
			return m.openVersionScreen()
		case key.Matches(msg, shared.Keys.Help):
			return m.toggleHelp(), nil
		case key.Matches(msg, shared.Keys.Start):
			if m.selectedCount() > 0 || m.allowEmpty {
				slog.Info("selection confirmed", "selected", m.selectedCount())
				return m, func() tea.Msg {
					return shared.SelectionConfirmedMsg{
						Components:          m.components,
						Selected:            m.selected,
						VersionRequirements: m.versionRequirements,
					}
				}
			}
		}
	case shared.VersionSelectedMsg:
		if msg.Version == "" {
			delete(m.versionRequirements, msg.ComponentID)
		} else {
			m.versionRequirements[msg.ComponentID] = msg.Version
		}
		return m.refreshSelectionRows(), nil
	}
	return m, nil
}

func (m Model) View() string {
	var b strings.Builder

	b.WriteString(m.table.View())
	if m.targetLabel != "" {
		b.WriteString("\n" + shared.MutedStyle.Render(m.targetLabel))
	}
	if reason := m.disabledReasons[m.table.Cursor()]; reason != "" {
		b.WriteString("\n" + shared.MutedStyle.Render(reason))
	}
	b.WriteString("\n")
	if hint := m.scrollHint(); hint != "" {
		b.WriteString(hint)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(m.statusBarView())
	b.WriteString("\n\n")
	b.WriteString(m.helpView())

	return b.String()
}

func (m Model) helpView() string {
	return m.help.View(shared.Keys)
}

func newSelectionTable(components []entity.Component, selected map[int]bool, versionRequirements map[string]string) table.Model {
	cols := []table.Column{
		{Title: "Sel", Width: 6},
		{Title: "Component", Width: 26},
	}

	t := table.New(
		table.WithColumns(cols),
		table.WithStyles(shared.SelectionTableStyles()),
	)
	t.SetRows(selectionRows(components, selected, versionRequirements))
	t.SetWidth(shared.TableWidth(0))
	return t
}

func selectionRows(components []entity.Component, selected map[int]bool, versionRequirements map[string]string) []table.Row {
	rows := make([]table.Row, 0, len(components))
	for i, c := range components {
		mark := uncheckedMark
		if selected[i] {
			mark = checkedMark
		}
		name := c.Name
		if pin, ok := versionRequirements[c.ID]; ok && pin != "" {
			name = fmt.Sprintf("%s @%s", c.Name, pin)
		}
		rows = append(rows, table.Row{mark, name})
	}
	return rows
}

func (m Model) toggleAt(i int) Model {
	if i < 0 || i >= len(m.components) || m.disabledReasons[i] != "" {
		return m
	}
	m.selected[i] = !m.selected[i]
	return m.refreshSelectionRows()
}

// selectAll selects add-ons, leaving the explicitly opt-in server base unchanged.
func (m Model) selectAll() Model {
	for i := range m.components {
		if !m.components[i].IsServerBase() && m.disabledReasons[i] == "" {
			m.selected[i] = true
		}
	}
	return m.refreshSelectionRows()
}

// deselectAll clears the selection of every component.
func (m Model) deselectAll() Model {
	for i := range m.components {
		m.selected[i] = false
	}
	return m.refreshSelectionRows()
}

// openVersionScreen emits a command to navigate to the version selection
// screen for the currently highlighted component.
func (m Model) openVersionScreen() (Model, tea.Cmd) {
	cursor := m.table.Cursor()
	if cursor < 0 || cursor >= len(m.components) {
		return m, nil
	}
	c := m.components[cursor]
	if len(c.Versions) == 0 || m.disabledReasons[cursor] != "" {
		return m, nil
	}
	slog.Debug("opening version screen", "component", c.ID)
	return m, func() tea.Msg {
		return shared.OpenVersionScreenMsg{
			ComponentIndex:      cursor,
			Components:          m.components,
			Selected:            m.selected,
			VersionRequirements: m.versionRequirements,
		}
	}
}

// Selected reports whether the component at index i is currently selected.
func (m Model) Selected(i int) bool {
	return m.selected[i]
}

// SelectedRequirement returns the pinned version (or empty) for the component
// with the given id.
func (m Model) SelectedRequirement(id string) string {
	return m.versionRequirements[id]
}

// refreshSelectionRows rebuilds the table rows so the selection markers stay
// in sync with the current selection state.
func (m Model) refreshSelectionRows() Model {
	rows := selectionRows(m.components, m.selected, m.versionRequirements)
	for i := range rows {
		if m.disabledReasons[i] != "" {
			rows[i][0] = "×"
		}
	}
	m.table.SetRows(rows)
	return m
}

func (m Model) toggleHelp() Model {
	m.showHelp = !m.showHelp
	m.help.ShowAll = m.showHelp
	return m
}

func (m Model) statusBarView() string {
	return shared.StatusBarStyle.Render(fmt.Sprintf(
		" %d/%d selected",
		m.selectedCount(),
		len(m.components),
	))
}

func (m Model) selectedCount() int {
	n := 0
	for i := range m.components {
		if m.selected[i] {
			n++
		}
	}
	return n
}

// selectedComponents returns the selected components in catalog order.
func (m Model) selectedComponents() []entity.Component {
	out := make([]entity.Component, 0, len(m.components))
	for i, c := range m.components {
		if m.selected[i] {
			out = append(out, c)
		}
	}
	return out
}

// selectionVisibleRows computes how many component rows the table can display
// within the root-owned viewport, independent of the table widget itself. One
// line below the table is always reserved for the scroll hint.
func (m Model) selectionVisibleRows() int {
	below := 2 + // blank + status bar border
		lipgloss.Height(m.statusBarView()) +
		1 + // blank
		lipgloss.Height(m.helpView()) +
		1 // scroll hint line
	if m.targetLabel != "" {
		below += 2
	} // target and compatible/disabled reason
	h := m.content.Height - below
	if h < 3 {
		h = 3
	}
	return h - 2 // minus the two header lines (title + bottom border)
}

// selectionTableHeight returns the number of lines the selection table may
// occupy so that it scrolls instead of overflowing on small viewports.
func (m Model) selectionTableHeight() int {
	return m.selectionVisibleRows() + 2
}

// selectionScrollable reports whether the component list is longer than the
// table can show at once.
func (m Model) selectionScrollable() bool {
	return len(m.components) > m.selectionVisibleRows()
}

// rowAt converts a viewport-relative Y coordinate into a table row index. The
// table renders at the top of the viewport and its header takes two lines
// (title + bottom border), so the first data row sits two lines below.
func (m Model) rowAt(y int) int {
	return y - 2
}

// updateMouse routes mouse events; the cursor follows the pointer and a left
// click toggles the hovered row.
func (m Model) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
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
				return m.toggleAt(row), nil
			}
		}
	}
	return m, nil
}

// scrollHint returns a hint that the component list overflows the visible
// area and can be scrolled, with an arrow pointing at the hidden rows.
func (m Model) scrollHint() string {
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
	return shared.MutedStyle.Render(strings.Join(parts, "  ·  "))
}
