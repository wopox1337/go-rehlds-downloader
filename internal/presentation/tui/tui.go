package tui

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/confirm"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/done"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/ostarget"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/selection"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/version"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/welcome"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
)

const (
	title = "ReHLDS Downloader"

	minTerminalWidth  = 84
	minTerminalHeight = 24
)

// screenID identifies the active screen for the shared chrome (step bar).
type screenID int

const (
	screenWelcome screenID = iota
	screenOS
	screenSelect
	screenVersion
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
	deps                deps
	components          []entity.Component
	outputPath          string
	targetOS            entity.OS
	targetGame          entity.Game
	selected            map[int]bool
	versionRequirements map[string]string

	screen tea.Model
	cur    screenID

	// width/height store the actual terminal dimensions (never clamped); the
	// derived layout is what screens receive.
	width  int
	height int
	layout shared.Layout

	terminalTooSmall bool
	quitting         bool
}

// Run starts the interactive TUI in the alternate screen buffer with mouse
// support and spring-animated progress.
func Run(ctx context.Context, application *app.Application) error {
	m := newModel(ctx, application)
	m.screen = welcome.New()
	port.Observe(ctx, "tui_welcome", 0, 0, 0)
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
		deps:                deps{ctx: ctx, application: application},
		components:          components,
		outputPath:          application.DefaultOutPath(),
		selected:            make(map[int]bool),
		versionRequirements: make(map[string]string),
		screen:              welcome.New(),
		cur:                 screenWelcome,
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
			port.Observe(m.deps.ctx, "tui_narrow_terminal", 0, 0, 0)
			return m, nil
		}
		// The root is the single owner of the terminal dimensions: it stores
		// the actual size (never truncating a wider terminal) and derives the
		// application layout, then hands the body viewport to the screen.
		m.layout = shared.NewLayout(msg.Width, msg.Height)
		nm, cmd := m.forwardViewport()
		m.screen = nm
		return m, cmd

	case shared.ContinueMsg:
		return m.switchTo(screenOS, ostarget.New()), nil

	case shared.OSConfirmedMsg:
		m.targetOS = msg.TargetOS
		m.targetGame = entity.Game{}
		slog.Info("target OS set", "os", string(m.targetOS))
		return m.switchTo(screenSelect, selection.New(m.components, m.selected, m.versionRequirements)), nil

	case shared.BackMsg:
		if msg.VersionRequirements != nil {
			m.versionRequirements = msg.VersionRequirements
		}
		return m.switchTo(screenSelect, selection.New(msg.Components, msg.Selected, m.versionRequirements)), nil

	case shared.BackToOSMsg:
		m.selected = msg.Selected
		if msg.VersionRequirements != nil {
			m.versionRequirements = msg.VersionRequirements
		}
		slog.Debug("going back to target OS")
		return m.switchTo(screenOS, ostarget.New()), nil

	case shared.BackToWelcomeMsg:
		m.targetOS = ""
		slog.Debug("going back to welcome")
		return m.switchTo(screenWelcome, welcome.New()), nil

	case shared.SelectionConfirmedMsg:
		m.versionRequirements = msg.VersionRequirements
		m.selected = msg.Selected
		m.targetGame = entity.Game{}
		baseSelected := false
		for i, c := range msg.Components {
			if msg.Selected[i] && c.IsServerBase() {
				baseSelected = true
				break
			}
		}
		if baseSelected {
			games := compatibleServerGames(m.deps.application.Catalog.Games(), msg.Components, msg.Selected, m.targetOS)
			hint := "Choose one game. Only games compatible with the selected components are shown."
			if m.targetOS == "" {
				hint = "HLDS requires one OS. Press Esc twice and choose Linux or Win32."
			} else if len(games) == 0 {
				hint = "No game supports this combination. Press Esc to revise the component selection."
			}
			return m.switchTo(screenSelect, ostarget.NewGames(games, hint)), nil
		}
		c := confirm.New(m.deps.ctx, m.deps.application.GetRelease, msg.Components, msg.Selected, m.targetOS, m.versionRequirements)
		return m.switchTo(screenConfirm, c), c.Init()

	case shared.ServerGameCancelledMsg:
		return m.switchTo(screenSelect, selection.New(m.components, m.selected, m.versionRequirements)), nil

	case shared.ServerGameConfirmedMsg:
		m.targetGame = msg.Game
		c := confirm.New(m.deps.ctx, m.deps.application.GetRelease, m.components, m.selected, m.targetOS, m.versionRequirements)
		return m.switchTo(screenConfirm, c), c.Init()

	case shared.DownloadRequestedMsg:
		d := download.New(m.deps.ctx, m.deps.application.Download, msg.Components, msg.Releases, msg.TargetOS, m.layout.Body, m.outputPath, msg.VersionRequirements, m.targetGame)
		return m.switchTo(screenDownload, d), d.Init()

	case shared.OpenVersionScreenMsg:
		if msg.ComponentIndex >= 0 && msg.ComponentIndex < len(msg.Components) {
			m.selected = msg.Selected
			c := msg.Components[msg.ComponentIndex]
			pinned := m.versionRequirements[c.ID]
			v := version.New(c, pinned)
			return m.switchTo(screenVersion, v), nil
		}
		return m, nil

	case shared.VersionSelectedMsg:
		if msg.Version == "" {
			delete(m.versionRequirements, msg.ComponentID)
		} else {
			m.versionRequirements[msg.ComponentID] = msg.Version
		}
		sel := selection.New(m.components, m.selected, m.versionRequirements)
		return m.switchTo(screenSelect, sel), nil

	case download.FinishedMsg:
		if msg.Err != nil {
			slog.Error("download run finished with error", "error", msg.Err)
		} else {
			slog.Info("download run finished", "results", len(msg.Results))
		}
		failed := 0
		for _, result := range msg.Results {
			if result.Err != nil {
				failed++
			}
		}
		total := len(msg.Results)
		if msg.Err != nil && failed == 0 {
			total++
			failed++
		}
		port.Observe(m.deps.ctx, "tui_done", msg.Duration, total, failed)
		return m.switchTo(screenDone, done.New(msg.Results, msg.Err, msg.Components, msg.Duration)), nil

	case shared.QuitMsg:
		m.quitting = true
		return m, tea.Quit

	default:
		// Mouse events are translated to viewport-relative coordinates so
		// screens never interpret the outer frame/header geometry when
		// hit-testing their own widgets.
		if me, ok := msg.(tea.MouseMsg); ok && m.layout.Body.Width > 0 {
			me.X -= m.layout.Body.X
			me.Y -= m.layout.Body.Y
			msg = me
		}
		nm, cmd := m.screen.Update(msg)
		m.screen = nm
		return m, cmd
	}
}

func compatibleServerGames(games []entity.Game, components []entity.Component, selected map[int]bool, platform entity.OS) []entity.Game {
	if platform == "" {
		return nil
	}
	var compatible []entity.Game
	for _, game := range games {
		ok := true
		for i, c := range components {
			if selected[i] && !c.CompatibleWithTarget(entity.Target{Game: game, Platform: platform}) {
				ok = false
				break
			}
		}
		if ok {
			compatible = append(compatible, game)
		}
	}
	return compatible
}

// switchTo replaces the active screen and records the new step for the chrome.
// The current root-owned viewport is forwarded to the new screen right away so
// it lays out its widgets immediately instead of waiting for the next
// WindowSizeMsg.
func (m model) switchTo(id screenID, s tea.Model) model {
	if m.cur != id {
		switch id {
		case screenOS:
			port.Observe(m.deps.ctx, "tui_os", 0, 0, 0)
		case screenSelect:
			port.Observe(m.deps.ctx, "tui_select", 0, 0, 0)
		case screenVersion:
			port.Observe(m.deps.ctx, "tui_version", 0, 0, 0)
		case screenConfirm:
			port.Observe(m.deps.ctx, "tui_confirm", 0, 0, 0)
		case screenDownload:
			port.Observe(m.deps.ctx, "tui_download", 0, 0, 0)
		}
	}
	m.cur = id
	m.screen = s
	if m.layout.Body.Width > 0 && m.layout.Body.Height > 0 {
		nm, _ := m.forwardViewport()
		m.screen = nm
	}
	return m
}

// forwardViewport sends the current body viewport and derived content rect to
// the active screen so it lays out relative to them instead of the terminal
// size.
func (m model) forwardViewport() (tea.Model, tea.Cmd) {
	if m.screen == nil {
		return m.screen, nil
	}
	nm, cmd := m.screen.Update(shared.ViewportMsg{Viewport: m.layout.Body, Content: m.layout.Content})
	return nm, cmd
}

func (m model) View() string {
	if m.quitting {
		return ""
	}

	if m.terminalTooSmall {
		return m.sizeWarningView()
	}

	body := ""
	if m.screen != nil {
		body = m.screen.View()
	}
	// Render the header and body at the stable Content rect so the framed total
	// geometry is identical for every screen: the width is capped/centered
	// (never stretched across a wide terminal) and the body is padded/clipped to
	// exactly Content.Height rows, so a screen that renders fewer or more lines
	// cannot change the outer height when switching screens.
	header := shared.ConstrainWidth(m.headerView(), m.layout.Content.Width)
	body = shared.ConstrainHeight(body, m.layout.Content.Width, m.layout.Content.Height)
	framed := m.framed(header + "\n\n" + body)
	// Center the frame horizontally within the terminal body so wide terminals
	// show the UI centered rather than stretched across the whole width.
	return shared.ConstrainBlock(framed, m.layout.Body.Width+shared.FrameChromeWidth)
}

// framed wraps a screen body in the shared rounded border so every step of the
// flow looks like one application.
func (m model) framed(body string) string {
	return shared.FrameStyle.Render(body)
}

func (m model) sizeWarningView() string {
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
	return m.framed(body.String())
}

// headerView renders the shared chrome: title, step bar and subtitle.
func (m model) headerView() string {
	return lipgloss.JoinVertical(lipgloss.Left, m.titleBarView(), m.subtitleView())
}

// titleBarView stacks the title and the step bar to form the app chrome.
func (m model) titleBarView() string {
	return lipgloss.JoinVertical(lipgloss.Left, m.titleView(), m.tabsView())
}

func (m model) titleView() string {
	return shared.TitleStyle.Render(title)
}

func (m model) subtitleView() string {
	switch m.cur {
	case screenWelcome:
		return shared.SubtitleStyle.Render("Welcome")
	case screenOS:
		return shared.SubtitleStyle.Render("Select target OS")
	case screenSelect:
		return shared.SubtitleStyle.Render("Select components")
	case screenVersion:
		return shared.SubtitleStyle.Render("Select version")
	case screenConfirm:
		return shared.SubtitleStyle.Render("Confirm versions")
	case screenDownload:
		return shared.SubtitleStyle.Render("Downloading...")
	default:
		return shared.SubtitleStyle.Render("Done")
	}
}

// tabsView renders the step bar; the current step is highlighted.
func (m model) tabsView() string {
	steps := []struct {
		num    string
		label  string
		active bool
	}{
		{"0", "Intro", m.cur == screenWelcome},
		{"1", "OS", m.cur == screenOS},
		{"2", "Select", m.cur == screenSelect || m.cur == screenVersion},
		{"3", "Confirm", m.cur == screenConfirm},
		{"4", "Download", m.cur == screenDownload},
		{"5", "Done", m.cur == screenDone},
	}

	cells := make([]string, 0, len(steps))
	for _, s := range steps {
		style := shared.TabInactiveStyle
		if s.active {
			style = shared.TabActiveStyle
		}
		// The tab cells carry their own horizontal padding via the tab
		// styles, so the label itself stays compact to keep all six steps
		// within the minimum supported width (minTerminalWidth).
		label := fmt.Sprintf("%s · %s", s.num, s.label)
		cells = append(cells, style.Render(label))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, cells...)
}

// clampTerminalSize validates the minimum supported terminal dimensions. The
// minimums are a floor, not a fixed layout size: the actual terminal width is
// always preserved and handed to the layout so wider terminals use all their
// available space.
func clampTerminalSize(width, height int) (int, int, bool) {
	tooSmall := width < minTerminalWidth || height < minTerminalHeight
	return width, height, tooSmall
}
