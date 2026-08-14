package tui

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/confirm"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/done"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/ostarget"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/selection"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/welcome"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
)

const (
	title = "ReHLDS Downloader"

	minTerminalWidth  = 84
	minTerminalHeight = 24
	maxTerminalHeight = 50
)

// screenID identifies the active screen for the shared chrome (step bar).
type screenID int

const (
	screenWelcome screenID = iota
	screenOS
	screenSelect
	screenConfirm
	screenDownload
	screenDone
)

// deps groups the dependencies the router needs to build screens. The router
// is the composition point: screens receive only the pieces they need.
type deps struct {
	ctx         context.Context
	application *app.Application
}

// model is the root TEA model: it owns the shared chrome and routes messages
// to the active screen. Each screen is its own tea.Model with its own
// Init/Update/View; screens communicate with the router through typed
// transition messages (see the shared package).
type model struct {
	deps       deps
	components []entity.Component
	outputPath string
	targetOS   entity.OS

	screen tea.Model
	cur    screenID

	width  int
	height int

	terminalTooSmall bool
	quitting         bool
}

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

func newModel(ctx context.Context, application *app.Application) model {
	components := application.Catalog.Handle(listcomponents.Query{})
	slog.Info("TUI started", "screen", "welcome", "components", len(components))
	return model{
		deps:       deps{ctx: ctx, application: application},
		components: components,
		outputPath: application.DefaultOutPath,
		screen:     welcome.New(),
		cur:        screenWelcome,
	}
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
		m.width, m.height, m.terminalTooSmall = clampTerminalSize(msg.Width, msg.Height)
		if m.terminalTooSmall {
			return m, nil
		}
		// Screens keep their own size and resize their widgets.
		nm, cmd := m.screen.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
		m.screen = nm
		return m, cmd

	case shared.ContinueMsg:
		return m.switchTo(screenOS, ostarget.New()), nil

	case shared.OSConfirmedMsg:
		m.targetOS = msg.TargetOS
		slog.Info("target OS set", "os", string(m.targetOS))
		return m.switchTo(screenSelect, selection.New(m.components, nil, m.outputPath)), nil

	case shared.BackMsg:
		return m.switchTo(screenSelect, selection.New(msg.Components, msg.Selected, m.outputPath)), nil

	case shared.SelectionConfirmedMsg:
		c := confirm.New(m.deps.ctx, m.deps.application.GetRelease, msg.Components, msg.Selected, m.outputPath, m.targetOS)
		return m.switchTo(screenConfirm, c), c.Init()

	case shared.DownloadRequestedMsg:
		d := download.New(m.deps.ctx, m.deps.application.Download, msg.Components, msg.Releases, msg.TargetOS, m.width)
		return m.switchTo(screenDownload, d), d.Init()

	case download.FinishedMsg:
		if msg.Err != nil {
			slog.Error("download run finished with error", "error", msg.Err)
		} else {
			slog.Info("download run finished", "results", len(msg.Results))
		}
		return m.switchTo(screenDone, done.New(msg.Results, msg.Err, msg.Components, msg.Duration)), nil

	case shared.QuitMsg:
		m.quitting = true
		return m, tea.Quit

	default:
		nm, cmd := m.screen.Update(msg)
		m.screen = nm
		return m, cmd
	}
}

// switchTo replaces the active screen and records the new step for the chrome.
// The current window size is forwarded to the new screen right away so it lays
// out its widgets immediately instead of waiting for the next WindowSizeMsg.
func (m model) switchTo(id screenID, s tea.Model) model {
	m.cur = id
	m.screen = s
	if m.width > 0 && m.height > 0 {
		nm, _ := s.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
		m.screen = nm
	}
	return m
}

func (m model) View() string {
	if m.quitting {
		return ""
	}

	if m.terminalTooSmall {
		return m.sizeWarningView()
	}

	layout := NewLayout(m.width, m.height)
	body := ""
	if m.screen != nil {
		body = m.screen.View()
	}
	header := layout.Header(title, int(m.cur))
	return layout.Frame(layout.Compose(header, body, ""))
}

func (m model) sizeWarningView() string {
	layout := NewLayout(m.width, m.height)
	var body strings.Builder
	body.WriteString(shared.TitleStyle.Render("Terminal too small"))
	body.WriteString("\n\n")
	body.WriteString(shared.MutedStyle.Render("This interface is optimized for a larger terminal."))
	body.WriteString("\n\n")
	body.WriteString(shared.AccentBoxStyle.Render(fmt.Sprintf("Please resize your terminal to at least %dx%d", minTerminalWidth, minTerminalHeight)))
	body.WriteString("\n")
	body.WriteString(shared.MutedStyle.Render(fmt.Sprintf("Current size: %dx%d", m.width, m.height)))
	body.WriteString("\n\n")
	body.WriteString(shared.MutedStyle.Render("Increase the window and the app will continue automatically."))
	return layout.Frame(body.String())
}

// clampTerminalSize caps the size handed to screens. The app renders a fixed
// minTerminalWidth-column layout, so wider terminals are clamped to that width
// to keep every screen's frame the same size.
func clampTerminalSize(width, height int) (int, int, bool) {
	tooSmall := width < minTerminalWidth || height < minTerminalHeight
	if width > minTerminalWidth {
		width = minTerminalWidth
	}
	if height > maxTerminalHeight {
		height = maxTerminalHeight
	}
	return width, height, tooSmall
}
