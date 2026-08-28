package welcome

import (
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
)

// Model is the welcome screen: a static intro that hands off to the component
// selection screen on Enter.
type Model struct {
	help     help.Model
	showHelp bool

	viewport shared.Rect
	content  shared.Rect
}

func New() Model {
	return Model{help: help.New()}
}

func (m Model) Init() tea.Cmd { return nil }

// Viewport returns the body viewport assigned to this screen.
func (m Model) Viewport() shared.Rect {
	return m.viewport
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case shared.ViewportMsg:
		m.viewport = msg.Viewport
		m.content = msg.Content
		m.help.Width = m.content.Width
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, shared.Keys.Quit):
			return m, shared.Quit()
		case key.Matches(msg, shared.Keys.Help):
			return m.toggleHelp(), nil
		case key.Matches(msg, shared.Keys.Start):
			return m, func() tea.Msg { return shared.ContinueMsg{} }
		}
	}
	return m, nil
}

func (m Model) View() string {
	var b strings.Builder

	b.WriteString(shared.TitleStyle.Render("  What this tool does"))
	b.WriteString("\n")
	b.WriteString(shared.MutedStyle.Render("Download the latest ReHLDS ecosystem binaries from GitHub releases."))
	b.WriteString("\n")
	b.WriteString(shared.MutedStyle.Render("Choose components, confirm exact versions, then start the download."))
	b.WriteString("\n")
	b.WriteString("\n")
	b.WriteString(shared.TitleStyle.Render("  How to use it"))
	b.WriteString("\n")
	b.WriteString(shared.MutedStyle.Render("- Use ↑/↓ or k/j to move."))
	b.WriteString("\n")
	b.WriteString(shared.MutedStyle.Render("- Press space to select a component."))
	b.WriteString("\n")
	b.WriteString(shared.MutedStyle.Render("- Press Enter to continue."))
	b.WriteString("\n\n")
	b.WriteString(shared.AccentBoxStyle.Render("Press Enter to get started or q to quit"))
	b.WriteString("\n\n")
	b.WriteString(m.helpView())

	return b.String()
}

func (m Model) helpView() string {
	start := shared.Keys.Start
	start.SetHelp("enter", "continue")
	return m.help.View(shared.BindingList{start, shared.Keys.Quit})
}

func (m Model) toggleHelp() Model {
	m.showHelp = !m.showHelp
	m.help.ShowAll = m.showHelp
	return m
}
