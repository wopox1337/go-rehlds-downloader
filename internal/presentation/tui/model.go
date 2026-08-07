package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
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
	screenConfirm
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
		tea.WithMouseAllMotion(),
	)
	_, err := p.Run()
	return err
}

type model struct {
	ctx         context.Context
	application *app.Application

	screen        screen
	components    []entity.Component
	selected      map[int]bool
	outputPath    string
	outputInput   textinput.Model
	editingOutput bool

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

	outputInput := textinput.New()
	outputInput.Placeholder = "./rehlds_output"
	outputInput.Width = 40

	m := model{
		ctx:         ctx,
		application: application,
		screen:      screenSelect,
		components:  components,
		selected:    selected,
		outputPath:  application.DefaultOutPath,
		outputInput: outputInput,
		spinner:     sp,
		help:        help.New(),
		downloads:   make(map[string]*componentProgress),
	}
	m.outputInput.SetValue(m.outputPath)
	m.table = newSelectionTable(components, selected)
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
		m.table.SetHeight(m.selectionTableHeight())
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
		m.cancelling = false
		// A cancelled run exits immediately: the user pressed q to leave.
		if msg.err == context.Canceled {
			m.quitting = true
			return m, tea.Quit
		}
		m.screen = screenDone
		m.results = msg.results
		m.err = msg.err
		return m, nil
	}

	return m, nil
}

func (m model) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.screen {
	case screenSelect:
		if m.editingOutput {
			return m.updateOutputInput(msg)
		}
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
		case key.Matches(msg, keys.EditOutput):
			m.startEditingOutput()
		case key.Matches(msg, keys.Help):
			m.toggleHelp()
		case key.Matches(msg, keys.Start):
			if m.selectedCount() > 0 {
				m.screen = screenConfirm
			}
		}

	case screenConfirm:
		switch {
		case key.Matches(msg, keys.Quit):
			m.quitting = true
			return m, tea.Quit
		case key.Matches(msg, keys.Back):
			m.screen = screenSelect
		case key.Matches(msg, keys.Help):
			m.toggleHelp()
		case key.Matches(msg, keys.Start):
			return m.startDownload(m.selectedComponents())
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

// startEditingOutput focuses the output path input so the user can type a new
// download directory. The field starts empty; Enter with no input keeps the
// current path, Esc discards the edit.
func (m *model) startEditingOutput() {
	m.outputInput.SetValue("")
	m.editingOutput = true
	m.outputInput.Focus()
}

// updateOutputInput routes keys to the text input while the output path is
// being edited. Enter commits the new path, Esc cancels the edit.
func (m *model) updateOutputInput(msg tea.KeyMsg) (model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		if v := strings.TrimSpace(m.outputInput.Value()); v != "" {
			m.outputPath = v
		}
		m.editingOutput = false
		m.outputInput.Blur()
	case "esc":
		m.outputInput.SetValue(m.outputPath)
		m.editingOutput = false
		m.outputInput.Blur()
	default:
		var cmd tea.Cmd
		m.outputInput, cmd = m.outputInput.Update(msg)
		return *m, cmd
	}
	return *m, nil
}

func (m *model) toggleHelp() {
	m.showHelp = !m.showHelp
	m.help.ShowAll = m.showHelp
}

// helpView renders the help for the current screen, showing only relevant keys.
func (m model) helpView() string {
	switch m.screen {
	case screenDone:
		return m.help.View(bindingList{keys.ReRun, keys.Quit})
	case screenDownload:
		return m.help.View(bindingList{keys.Quit})
	case screenConfirm:
		start := keys.Start
		start.SetHelp("enter", "download")
		return m.help.View(bindingList{keys.Back, start, keys.Quit})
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
		return subtitleStyle.Render("Select components — space toggle · a all · d none · o output · enter confirm")
	case screenConfirm:
		return subtitleStyle.Render("Confirm selection — enter download · esc back")
	case screenDownload:
		return subtitleStyle.Render("Downloading...")
	default:
		return subtitleStyle.Render("Done")
	}
}

// tabsView renders the step bar; the current step is highlighted.
func (m model) tabsView() string {
	steps := []struct {
		num    string
		label  string
		active bool
	}{
		{"1", "Select", m.screen == screenSelect},
		{"2", "Confirm", m.screen == screenConfirm},
		{"3", "Download", m.screen == screenDownload},
		{"4", "Done", m.screen == screenDone},
	}

	cells := make([]string, 0, len(steps))
	for _, s := range steps {
		style := tabInactiveStyle
		if s.active {
			style = tabActiveStyle
		}
		label := fmt.Sprintf(" %s · %s ", s.num, s.label)
		cells = append(cells, style.Render(label))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, cells...)
}

// titleBarView stacks the title and the step bar to form the app chrome.
func (m model) titleBarView() string {
	return lipgloss.JoinVertical(lipgloss.Left,
		m.titleView(),
		m.tabsView(),
	)
}
