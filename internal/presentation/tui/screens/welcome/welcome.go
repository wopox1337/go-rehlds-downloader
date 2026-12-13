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
	help               help.Model
	showHelp           bool
	analyticsAvailable bool
	analyticsEnabled   bool

	viewport shared.Rect
	content  shared.Rect
}

func New() Model {
	return Model{help: help.New()}
}

func (m Model) WithAnalytics(available, enabled bool) Model {
	m.analyticsAvailable, m.analyticsEnabled = available, enabled
	return m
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
		case m.analyticsAvailable && msg.String() == "t":
			return m, func() tea.Msg { return shared.AnalyticsToggleMsg{} }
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

	b.WriteString(shared.TitleStyle.Render("Early builds: optional diagnostics"))
	b.WriteString("\n")
	b.WriteString("Share screen visits, built-in choices and error categories")
	b.WriteString("\n")
	b.WriteString("to improve this tool. Sent to GA4 and Yandex Metrica.")
	b.WriteString("\n")
	b.WriteString("No file paths, tokens, or logs are sent.")
	b.WriteString("\n")
	switch {
	case !m.analyticsAvailable:
		b.WriteString("Diagnostics unavailable: no data will be sent.")
	case m.analyticsEnabled:
		b.WriteString("[t] Turn off diagnostics for this run (ON)")
	default:
		b.WriteString("[t] Turn on diagnostics for this run (OFF)")
	}
	b.WriteString("\n\n")
	b.WriteString(shared.TitleStyle.Render("  What this tool does"))
	b.WriteString("\n")
	b.WriteString(shared.MutedStyle.Render("Download the latest ReHLDS ecosystem binaries from GitHub releases."))
	b.WriteString("\n")
	b.WriteString(shared.MutedStyle.Render("Choose components, confirm exact versions, then start the download."))
	b.WriteString("\n")
	b.WriteString("\n")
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
