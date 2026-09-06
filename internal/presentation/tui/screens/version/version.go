package version

import (
	"fmt"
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
	// ASCII markers so the row glyphs render on any terminal, including
	// Windows where the Unicode circle/diamond rendered as a box.
	defaultMark   = "*"
	pinnedMark    = ">"
	emptyMark     = " "
	yankedLabel   = "yanked"
	defaultLabel  = "default"
	selectedLabel = "selected"
)

// Model is the version selection screen: a table of declared versions for a
// single component so the user can pin an explicit version or keep "default"
// (catalog-declared, no explicit pin).
type Model struct {
	component entity.Component
	pinned    string // current pinned version id, empty = default (no pin)

	cursor int // cursor in the version table

	table    table.Model
	help     help.Model
	showHelp bool

	// viewport is the root-owned body region this screen renders into, and
	// content is the stable inner region it lays its widgets out within.
	viewport shared.Rect
	content  shared.Rect
}

// New creates a version selection screen for the given component. pinned is
// the currently pinned version id (empty means "use default / no pin").
func New(component entity.Component, pinned string) Model {
	m := Model{
		component: component,
		pinned:    pinned,
		table:     newVersionTable(component, pinned),
		help:      help.New(),
	}
	return m
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case shared.ViewportMsg:
		m.viewport = msg.Viewport
		m.content = msg.Content
		m.help.Width = m.content.Width
		m.table.SetWidth(m.tableWidth())
		m.table.SetHeight(m.versionTableHeight())
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, shared.Keys.Quit):
			return m, shared.Quit()
		case key.Matches(msg, shared.Keys.Back):
			return m, m.cancel()
		case key.Matches(msg, shared.Keys.Up):
			if next := m.findNonYankedUp(); next >= 0 {
				m.table.SetCursor(next)
				m.cursor = next
			}
		case key.Matches(msg, shared.Keys.Down):
			if next := m.findNonYankedDown(); next >= 0 {
				m.table.SetCursor(next)
				m.cursor = next
			}
		case key.Matches(msg, shared.Keys.Toggle), key.Matches(msg, shared.Keys.Start):
			if m.isYankedAtCursor() {
				return m, nil
			}
			return m, m.selectCurrent()
		case key.Matches(msg, shared.Keys.Help):
			m.showHelp = !m.showHelp
			m.help.ShowAll = m.showHelp
		}
	}
	return m, nil
}

func (m Model) View() string {
	var b strings.Builder

	b.WriteString(shared.SelectedStyle.Render(m.component.Name))
	b.WriteString("\n\n")

	if !m.hasVersions() {
		b.WriteString(shared.MutedStyle.Render("Default (no version metadata)"))
		b.WriteString("\n\n")
		b.WriteString(shared.MutedStyle.Render("This component has no declared versions."))
		b.WriteString("\n\n")
		b.WriteString(m.helpView())
		return b.String()
	}

	b.WriteString(m.table.View())
	b.WriteString("\n\n")
	b.WriteString(m.statusBarView())
	b.WriteString("\n\n")
	b.WriteString(m.helpView())

	return b.String()
}

func (m Model) hasVersions() bool {
	return len(m.component.Versions) > 0
}

// cancel returns to the selection screen without changing the pin.
func (m Model) cancel() tea.Cmd {
	return func() tea.Msg {
		return shared.VersionSelectedMsg{
			ComponentID: m.component.ID,
			Version:     m.pinned,
		}
	}
}

// selectCurrent emits the version at the cursor as the selected pin. If the
// cursor is on the default (first non-yanked) row and no explicit pin is set,
// this clears the pin (empty = default / no pin).
func (m Model) selectCurrent() tea.Cmd {
	return func() tea.Msg {
		version := m.versionAtCursor()
		return shared.VersionSelectedMsg{
			ComponentID: m.component.ID,
			Version:     version,
		}
	}
}

// isYankedAtCursor reports whether the version at the cursor is yanked.
func (m Model) isYankedAtCursor() bool {
	if !m.hasVersions() || m.cursor < 0 || m.cursor >= len(m.component.Versions) {
		return false
	}
	return m.component.Versions[m.cursor].Yanked
}

// findNonYankedUp returns the nearest non-yanked version index above
// the current cursor, skipping yanked versions. Returns -1 if none found.
func (m Model) findNonYankedUp() int {
	if !m.hasVersions() {
		return -1
	}
	for i := m.cursor - 1; i >= 0; i-- {
		if !m.component.Versions[i].Yanked {
			return i
		}
	}
	return -1
}

// findNonYankedDown returns the nearest non-yanked version index below
// the current cursor, skipping yanked versions. Returns -1 if none found.
func (m Model) findNonYankedDown() int {
	if !m.hasVersions() {
		return -1
	}
	for i := m.cursor + 1; i < len(m.component.Versions); i++ {
		if !m.component.Versions[i].Yanked {
			return i
		}
	}
	return -1
}

// versionAtCursor returns the version id at the table cursor, or "" for the
// implicit default row.
func (m Model) versionAtCursor() string {
	if !m.hasVersions() {
		return ""
	}
	if m.cursor < 0 || m.cursor >= len(m.component.Versions) {
		return ""
	}
	return m.component.Versions[m.cursor].Version
}

func (m Model) helpView() string {
	return m.help.View(shared.BindingList{shared.Keys.Back, shared.Keys.Toggle, shared.Keys.Help, shared.Keys.Quit})
}

func (m Model) statusBarView() string {
	if m.pinned == "" {
		return shared.StatusBarStyle.Render(" Pinned: default (no pin)")
	}
	return shared.StatusBarStyle.Render(fmt.Sprintf(" Pinned: %s", m.pinned))
}

func (m Model) tableWidth() int {
	w := shared.TableWidth(m.content.Width)
	if w < 40 {
		w = 40
	}
	return w
}

func (m Model) versionTableHeight() int {
	// The screen's own first line (component name + blank) sits above the
	// table; only this local chrome is accounted for, never the root frame.
	above := 2   // component name + blank
	below := 2 + // blank + status bar
		lipgloss.Height(m.statusBarView()) +
		1 + // blank
		lipgloss.Height(m.helpView())
	h := m.content.Height - above - below
	if h < 3 {
		h = 3
	}
	return h + 2 // +2 for table header
}

func (m Model) tableHeight() int {
	return m.versionTableHeight()
}

func newVersionTable(component entity.Component, pinned string) table.Model {
	cols := []table.Column{
		{Title: " ", Width: 2},
		{Title: "Version", Width: 16},
		{Title: "Status", Width: 10},
		{Title: "Dependencies", Width: 36},
	}

	t := table.New(
		table.WithColumns(cols),
		table.WithStyles(shared.SelectionTableStyles()),
	)
	t.SetRows(versionRows(component, pinned))
	t.SetWidth(64)
	return t
}

func versionRows(component entity.Component, pinned string) []table.Row {
	versions := component.Versions
	if len(versions) == 0 {
		return nil
	}

	defaultIdx := -1
	for i, v := range versions {
		if !v.Yanked {
			defaultIdx = i
			break
		}
	}

	rows := make([]table.Row, 0, len(versions))
	for i, v := range versions {
		marker := emptyMark
		if i == defaultIdx {
			marker = defaultMark
		}
		if pinned != "" && v.Version == pinned {
			marker = pinnedMark
		}

		status := ""
		if v.Yanked {
			status = yankedLabel
		} else if i == defaultIdx {
			status = defaultLabel
		}
		if pinned != "" && v.Version == pinned {
			status = selectedLabel
		}

		deps := versionDeps(v)
		rows = append(rows, table.Row{marker, v.Version, status, deps})
	}
	return rows
}

func versionDeps(v entity.ComponentVersion) string {
	if len(v.Dependencies) == 0 {
		return "-"
	}
	ids := make([]string, 0, len(v.Dependencies))
	for _, d := range v.Dependencies {
		ids = append(ids, d.ID)
	}
	return strings.Join(ids, ", ")
}
