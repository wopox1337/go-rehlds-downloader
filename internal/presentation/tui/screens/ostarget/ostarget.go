package ostarget

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
)

const (
	checkedMark   = "●"
	uncheckedMark = "○"

	// optionRowOffset is how many viewport lines precede the option list:
	// the title, the subtitle and one blank line.
	optionRowOffset = 3
)

// option pairs a human-readable label with the target OS it selects. An empty
// OS stands for "all" (every OS, no filtering).
type option struct {
	label    string
	targetOS entity.OS
	game     entity.Game
	engine   EngineOption
}

// Model is the target OS selection screen: the user picks one OS to restrict
// downloads to, or All to fetch every OS source without filtering.
type Model struct {
	games       bool
	wizard      bool
	engines     bool
	gameMessage string
	options     []option
	cursor      int

	help     help.Model
	showHelp bool

	viewport shared.Rect
	content  shared.Rect
}

// New creates the OS selection screen with "All" preselected.
func New() Model {
	return Model{
		options: []option{
			{label: "All — every supported OS", targetOS: ""},
			{label: "Linux", targetOS: entity.OSLinux},
			{label: "Win32", targetOS: entity.OSWin32},
		},
		help: help.New(),
	}
}

// NewWizard prescribes a single-platform starting point for the common
// install flow. The download-all option is still available explicitly.
func NewWizard(preferred entity.OS) Model {
	m := New()
	m.wizard = true
	if preferred == "" {
		preferred = shared.EffectiveTargetOS()
	}
	m.options = []option{
		{label: "Linux x86", targetOS: entity.OSLinux},
		{label: "Windows x86", targetOS: entity.OSWin32},
		{label: "All platforms — add-on archives only"},
	}
	for i, o := range m.options {
		if o.targetOS == preferred {
			m.cursor = i
		}
	}
	return m
}

// NewGames reuses the target chooser for a selected clean server base.
func NewGames(games []entity.Game, message string) Model {
	m := Model{games: true, gameMessage: message, help: help.New()}
	for _, game := range games {
		m.options = append(m.options, option{label: game.DisplayName(), game: game})
	}
	return m
}

// EngineOption describes one engine choice or why it is unavailable.
type EngineOption struct {
	Label          string
	Engine         entity.ServerEngine
	DisabledReason string
}

func NewEngines(options []EngineOption, message string) Model {
	m := Model{engines: true, gameMessage: message, help: help.New()}
	for _, e := range options {
		m.options = append(m.options, option{label: e.Label, engine: e})
	}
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
	case tea.MouseMsg:
		return m.updateMouse(msg)
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, shared.Keys.Quit):
			return m, shared.Quit()
		case key.Matches(msg, shared.Keys.Back):
			if m.engines {
				return m, func() tea.Msg { return shared.ServerEngineCancelledMsg{} }
			}
			if m.games {
				return m, func() tea.Msg { return shared.ServerGameCancelledMsg{} }
			}
			return m, func() tea.Msg {
				return shared.BackToWelcomeMsg{}
			}
		case key.Matches(msg, shared.Keys.Up):
			if m.cursor > 0 {
				m.cursor--
			}
		case key.Matches(msg, shared.Keys.Down):
			if m.cursor < len(m.options)-1 {
				m.cursor++
			}
		case key.Matches(msg, shared.Keys.Toggle):
			return m.toggleAt(m.cursor)
		case key.Matches(msg, shared.Keys.Start):
			return m.toggleAt(m.cursor)
		case key.Matches(msg, shared.Keys.Help):
			return m.toggleHelp(), nil
		}
	}
	return m, nil
}

func (m Model) View() string {
	var b strings.Builder

	if m.engines {
		b.WriteString(shared.TitleStyle.Render("  Choose the server engine"))
		b.WriteString("\n")
		b.WriteString(shared.MutedStyle.Render(m.gameMessage))
	} else if m.games {
		b.WriteString(shared.TitleStyle.Render("  Choose the target game"))
		b.WriteString("\n")
		b.WriteString(shared.MutedStyle.Render(m.gameMessage))
	} else {
		b.WriteString(shared.TitleStyle.Render("  Choose the target OS"))
		b.WriteString("\n")
		if m.wizard {
			b.WriteString(shared.MutedStyle.Render("Choose the server OS, not the computer running this tool."))
		} else {
			b.WriteString(shared.MutedStyle.Render("Pick one OS to download only its archives, or All to fetch every OS."))
		}
	}
	b.WriteString("\n\n")

	first, last := m.visibleOptions()
	for i := first; i < last; i++ {
		o := m.options[i]
		mark := uncheckedMark
		if i == m.cursor {
			mark = checkedMark
		}
		line := fmt.Sprintf(" %s %s", mark, o.label)
		if o.engine.DisabledReason != "" {
			line += " — " + o.engine.DisabledReason
		}
		if i == m.cursor {
			b.WriteString(shared.SelectedStyle.Render(line))
		} else {
			b.WriteString(line)
		}
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(m.statusBarView())
	b.WriteString("\n\n")
	b.WriteString(m.helpView())

	return b.String()
}

// toggleAt emits the OSConfirmedMsg for the highlighted option so the router
// can remember the target OS and move on to component selection.
func (m Model) toggleAt(i int) (tea.Model, tea.Cmd) {
	if i < 0 || i >= len(m.options) {
		return m, nil
	}
	if m.engines {
		opt := m.options[i].engine
		if opt.DisabledReason != "" {
			return m, nil
		}
		return m, func() tea.Msg { return shared.ServerEngineConfirmedMsg{Engine: opt.Engine} }
	}
	if m.games {
		game := m.options[i].game
		return m, func() tea.Msg { return shared.ServerGameConfirmedMsg{Game: game} }
	}
	os := m.options[i].targetOS
	slog.Info("target OS selected", "os", string(os))
	return m, func() tea.Msg {
		return shared.OSConfirmedMsg{TargetOS: os}
	}
}

// TargetOS returns the OS of the currently highlighted option.
func (m Model) TargetOS() entity.OS {
	return m.options[m.cursor].targetOS
}

func (m Model) visibleOptions() (first, last int) {
	limit := len(m.options)
	if (m.games || m.engines) && m.content.Height > 0 {
		limit = min(limit, max(1, m.content.Height-optionRowOffset-5))
	}
	first = max(0, m.cursor-limit+1)
	return first, min(len(m.options), first+limit)
}

// optionAt maps a viewport-relative Y coordinate to the option under the
// pointer, or -1 when the pointer is not over the option list. Each option
// renders as a single line.
func (m Model) optionAt(y int) int {
	first, last := m.visibleOptions()
	row := y - optionRowOffset + first
	if row < first || row >= last {
		return -1
	}
	return row
}

// updateMouse routes mouse events: wheel and motion move the highlight, a left
// click selects the hovered option.
func (m Model) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.MouseWheelUp:
		if m.cursor > 0 {
			m.cursor--
		}
	case tea.MouseWheelDown:
		if m.cursor < len(m.options)-1 {
			m.cursor++
		}
	case tea.MouseMotion:
		if row := m.optionAt(msg.Y); row >= 0 {
			m.cursor = row
		}
	case tea.MouseLeft:
		if msg.Action == tea.MouseActionPress {
			if row := m.optionAt(msg.Y); row >= 0 {
				m.cursor = row
				return m.toggleAt(row)
			}
		}
	}
	return m, nil
}

func (m Model) toggleHelp() Model {
	m.showHelp = !m.showHelp
	m.help.ShowAll = m.showHelp
	return m
}

func (m Model) statusBarView() string {
	if len(m.options) == 0 {
		return ""
	}
	return shared.StatusBarStyle.Render(fmt.Sprintf(
		" Target: %s",
		m.options[m.cursor].label,
	))
}

func (m Model) helpView() string {
	return m.help.View(shared.Keys)
}
