package tui

import (
	"context"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
)

type screen int

const (
	screenSelect screen = iota
	screenDownload
	screenDone
)

const title = "ReHLDS Downloader"

// Run starts the interactive TUI in the alternate screen buffer with mouse
// support and spring-animated progress.
func Run(ctx context.Context, application *app.Application) error {
	m := newModel(ctx, application)
	p := tea.NewProgram(m,
		tea.WithContext(ctx),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	_, err := p.Run()
	return err
}

type model struct {
	ctx         context.Context
	application *app.Application

	screen     screen
	components []entity.Component
	selected   map[int]bool
	outputPath string

	table    table.Model
	spinner  spinner.Model
	help     help.Model
	showHelp bool

	width  int
	height int

	downloads      map[string]*componentProgress
	order          []string
	overall        progress.Model
	overallTarget  float64
	downloadCh     chan tea.Msg
	cancelDownload context.CancelFunc
	lastComponents []entity.Component
	cancelling     bool

	results []download.Result
	err     error

	quitting bool
}

func newModel(ctx context.Context, application *app.Application) model {
	components := application.Catalog.Handle(listcomponents.Query{})
	selected := make(map[int]bool, len(components))

	sp := spinner.New(
		spinner.WithSpinner(spinner.MiniDot),
		spinner.WithStyle(lipgloss.NewStyle().Foreground(accent)),
	)

	m := model{
		ctx:         ctx,
		application: application,
		screen:      screenSelect,
		components:  components,
		selected:    selected,
		outputPath:  application.DefaultOutPath,
		spinner:     sp,
		help:        help.New(),
		downloads:   make(map[string]*componentProgress),
	}
	m.table = newSelectionTable(components, selected, m.outputPath)
	return m
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.quitting {
		return m, tea.Quit
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.help.Width = msg.Width
		m.table.SetWidth(tableWidth(msg.Width))
		m.resizeProgressBars()
		return m, nil

	case tea.MouseEvent:
		return m.updateMouse(msg)

	case tea.KeyMsg:
		return m.updateKey(msg)

	case progressMsg:
		return m.updateProgress(msg)

	case progress.FrameMsg:
		return m.updateProgressFrame(msg)

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case downloadFinishedMsg:
		m.screen = screenDone
		m.results = msg.results
		m.err = msg.err
		m.cancelling = false
		return m, nil
	}

	return m, nil
}

func (m model) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.screen {
	case screenSelect:
		switch {
		case key.Matches(msg, keys.Quit):
			m.quitting = true
			return m, tea.Quit
		case key.Matches(msg, keys.Up):
			m.table.MoveUp(1)
		case key.Matches(msg, keys.Down):
			m.table.MoveDown(1)
		case key.Matches(msg, keys.Toggle):
			m.toggleAt(m.table.Cursor())
		case key.Matches(msg, keys.SelectAll):
			m.selectAll()
		case key.Matches(msg, keys.DeselectAll):
			m.deselectAll()
		case key.Matches(msg, keys.Help):
			m.toggleHelp()
		case key.Matches(msg, keys.Start):
			selected := m.selectedComponents()
			if len(selected) == 0 {
				return m, nil
			}
			return m.startDownload(selected)
		}

	case screenDownload:
		if key.Matches(msg, keys.Quit) {
			if m.cancelDownload != nil {
				m.cancelDownload()
			}
			m.cancelling = true
		}

	case screenDone:
		switch {
		case key.Matches(msg, keys.Quit):
			return m, tea.Quit
		case key.Matches(msg, keys.ReRun):
			return m.rerun()
		case key.Matches(msg, keys.Help):
			m.toggleHelp()
		}
	}

	return m, nil
}

func (m *model) toggleHelp() {
	m.showHelp = !m.showHelp
	m.help.ShowAll = m.showHelp
}

// helpView renders the help for the current screen, showing only relevant keys.
func (m model) helpView() string {
	switch m.screen {
	case screenDone:
		return m.help.View(keyMap{ReRun: keys.ReRun, Quit: keys.Quit})
	case screenDownload:
		return m.help.View(keyMap{Quit: keys.Quit})
	default:
		return m.help.View(keys)
	}
}

func (m *model) resizeProgressBars() {
	w := m.progressBarWidth()
	m.overall.Width = w
	for _, cp := range m.downloads {
		cp.progress.Width = w
	}
}

// rerun starts a new download run with the components from the last attempt.
func (m model) rerun() (tea.Model, tea.Cmd) {
	if len(m.lastComponents) == 0 {
		return m, nil
	}
	return m.startDownload(m.lastComponents)
}

func (m model) titleView() string {
	return titleStyle.Render(title)
}

func (m model) subtitleView() string {
	switch m.screen {
	case screenSelect:
		return subtitleStyle.Render("Select components — click to toggle · space · a all · d none · enter download")
	case screenDownload:
		return subtitleStyle.Render("Downloading...")
	default:
		return subtitleStyle.Render("Done")
	}
}
