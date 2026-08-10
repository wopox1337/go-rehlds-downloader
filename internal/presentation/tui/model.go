package tui

import (
	"context"
	"fmt"
	"log/slog"
	"time"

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
	screenWelcome screen = iota
	screenSelect
	screenConfirm
	screenDownload
	screenDone
)

const (
	title = "ReHLDS Downloader"

	minTerminalWidth  = 80
	minTerminalHeight = 20
	maxTerminalWidth  = 130
	maxTerminalHeight = 50
)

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

	screen     screen
	components []entity.Component
	selected   map[int]bool
	outputPath string

	// Releases are resolved on the confirm screen so the user can verify the
	// exact versions before the download starts.
	resolving  bool
	releases   map[string]entity.Release
	resolveErr error

	table    table.Model
	spinner  spinner.Model
	help     help.Model
	showHelp bool

	width  int
	height int

	terminalTooSmall bool

	downloads        map[string]*componentProgress
	order            []string
	overall          progress.Model
	overallTarget    float64
	downloadCh       chan tea.Msg
	cancelDownload   context.CancelFunc
	lastComponents   []entity.Component
	cancelling       bool
	downloadStart    time.Time
	downloadedBytes  int64
	downloadDuration time.Duration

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
		screen:      screenWelcome,
		components:  components,
		selected:    selected,
		outputPath:  application.DefaultOutPath,
		spinner:     sp,
		help:        help.New(),
		downloads:   make(map[string]*componentProgress),
	}
	m.table = newSelectionTable(components, selected)
	slog.Info("TUI started", "screen", "welcome", "components", len(components))
	return m
}

func (m model) Init() tea.Cmd {
	return nil
}

func clampTerminalSize(width, height int) (int, int, bool) {
	tooSmall := width < minTerminalWidth || height < minTerminalHeight
	if width > maxTerminalWidth {
		width = maxTerminalWidth
	}
	if height > maxTerminalHeight {
		height = maxTerminalHeight
	}
	return width, height, tooSmall
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.quitting {
		return m, tea.Quit
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height, m.terminalTooSmall = clampTerminalSize(msg.Width, msg.Height)
		m.help.Width = m.width
		if !m.terminalTooSmall {
			m.table.SetWidth(tableWidth(m.width))
			m.table.SetHeight(m.selectionTableHeight())
			m.resizeProgressBars()
		}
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
		if !m.spinnerActive() {
			cmd = nil
		}
		return m, cmd

	case releasesResolvedMsg:
		m.resolving = false
		m.releases = msg.releases
		m.resolveErr = msg.err
		if msg.err != nil {
			slog.Error("release resolution for confirm failed", "error", msg.err)
		} else {
			slog.Info("releases resolved for confirm", "count", len(msg.releases))
		}
		return m, nil

	case downloadFinishedMsg:
		m.cancelling = false
		// Always show the done screen, even after a cancellation, so the user
		// can see which components finished and which were interrupted.
		m.screen = screenDone
		m.results = msg.results
		m.err = msg.err
		m.downloadedBytes = totalDownloadedBytes(msg.results)
		if !m.downloadStart.IsZero() {
			m.downloadDuration = time.Since(m.downloadStart)
		}
		if msg.err != nil {
			slog.Error("download run finished with error", "error", msg.err)
		} else {
			slog.Info("download run finished", "results", len(msg.results))
		}
		return m, nil
	}

	return m, nil
}

func (m model) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.screen {
	case screenWelcome:
		switch {
		case key.Matches(msg, keys.Quit):
			m.quitting = true
			return m, tea.Quit
		case key.Matches(msg, keys.Start):
			m.screen = screenSelect
		}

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
		case key.Matches(msg, keys.Help):
			m.toggleHelp()
		case key.Matches(msg, keys.Start):
			if m.selectedCount() > 0 {
				slog.Info("selection confirmed", "selected", m.selectedCount())
				m.screen = screenConfirm
				m.releases = nil
				m.resolveErr = nil
				m.resolving = true
				return m, tea.Batch(m.spinner.Tick, m.resolveReleases(m.selectedComponents()))
			}
		}

	case screenConfirm:
		switch {
		case key.Matches(msg, keys.Quit):
			m.quitting = true
			return m, tea.Quit
		case key.Matches(msg, keys.Back):
			slog.Debug("going back to selection")
			m.screen = screenSelect
		case key.Matches(msg, keys.Help):
			m.toggleHelp()
		case key.Matches(msg, keys.Start):
			if m.canDownload() {
				return m.startDownload(m.selectedComponents())
			}
		}

	case screenDownload:
		if key.Matches(msg, keys.Quit) {
			slog.Info("user requested download cancellation")
			if m.cancelDownload != nil {
				m.cancelDownload()
			}
			m.cancelling = true
		}

	case screenDone:
		// Any key (or mouse click) exits the final screen.
		slog.Debug("exiting from done screen")
		return m, tea.Quit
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
	case screenWelcome:
		start := keys.Start
		start.SetHelp("enter", "continue")
		return m.help.View(bindingList{start, keys.Quit})
	case screenDownload:
		return m.help.View(bindingList{keys.Quit})
	case screenConfirm:
		if m.resolving {
			return m.help.View(bindingList{keys.Back, keys.Quit})
		}
		start := keys.Start
		start.SetHelp("enter", "download")
		return m.help.View(bindingList{keys.Back, start, keys.Quit})
	default:
		return m.help.View(keys)
	}
}

func (m *model) resizeProgressBars() {
	m.overall.Width = m.progressBarWidth()
	for _, cp := range m.downloads {
		cp.progress.Width = m.statusBarWidth()
	}
}

func totalDownloadedBytes(results []download.Result) int64 {
	var total int64
	for _, r := range results {
		if r.Err == nil {
			total += r.Asset.Size
		}
	}
	return total
}

func (m model) titleView() string {
	return titleStyle.Render(title)
}

func (m model) subtitleView() string {
	switch m.screen {
	case screenWelcome:
		return subtitleStyle.Render("Welcome")
	case screenSelect:
		return subtitleStyle.Render("Select components")
	case screenConfirm:
		return subtitleStyle.Render("Confirm versions")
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
		{"0", "Intro", m.screen == screenWelcome},
		{"1", "Select", m.screen == screenSelect},
		{"2", "Confirm", m.screen == screenConfirm},
		{"3", "Download", m.screen == screenDownload},
		{"4", "Done", m.screen == screenDone},
	}

	cells := make([]string, 0, len(steps))
	for i, s := range steps {
		style := tabInactiveStyle
		if s.active {
			style = tabActiveStyle
		}
		// Use spaces around the label so the tabs look like breadcrumbs
		// with breathing room: " 2 · Confirm ".
		label := fmt.Sprintf(" %s · %s ", s.num, s.label)
		// Append triangle only for non-final steps so the last "Done"
		// item doesn't render a trailing glyph.
		if i < len(steps)-1 {
			arrow := "❯"
			cells = append(cells, style.Render(label+arrow))
		} else {
			cells = append(cells, style.Render(label))
		}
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
