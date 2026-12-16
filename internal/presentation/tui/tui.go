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
	planview "github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/plan"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/selection"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/version"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/screens/welcome"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/listcomponents"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/resolve"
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
	screenGame
	screenEngine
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
	engine              entity.ServerEngine
	wizard              bool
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
		return m.switchTo(screenOS, ostarget.NewWizard(m.targetOS)), nil

	case shared.OSConfirmedMsg:
		m.targetOS = msg.TargetOS
		m.targetGame = entity.Game{}
		slog.Info("target OS set", "os", string(m.targetOS))
		m.wizard = m.targetOS != ""
		if m.wizard {
			m.selected = make(map[int]bool)
			m.versionRequirements = make(map[string]string)
			return m.gameScreen(), nil
		}
		return m.legacySelection(m.components, m.selected), nil

	case shared.BackMsg:
		if m.wizard {
			return m.addonScreen(), nil
		}
		if msg.VersionRequirements != nil {
			m.versionRequirements = msg.VersionRequirements
		}
		if msg.Components == nil {
			return m.legacySelection(m.components, m.selected), nil
		}
		return m.legacySelection(msg.Components, msg.Selected), nil

	case shared.BackToOSMsg:
		if m.wizard {
			return m.engineScreen(), nil
		}
		m.selected = msg.Selected
		if msg.VersionRequirements != nil {
			m.versionRequirements = msg.VersionRequirements
		}
		slog.Debug("going back to target OS")
		return m.switchTo(screenOS, ostarget.NewWizard(m.targetOS)), nil

	case shared.BackToWelcomeMsg:
		m.targetOS = ""
		slog.Debug("going back to welcome")
		return m.switchTo(screenWelcome, welcome.New()), nil

	case shared.SelectionConfirmedMsg:
		m.versionRequirements = msg.VersionRequirements
		m.selected = msg.Selected
		if m.wizard {
			reqs := m.engineRequirements()
			for i, c := range m.components {
				if m.selected[i] && !m.isEngineComponent(c) {
					reqs = append(reqs, entity.VersionRequirement{ID: c.ID, Version: m.versionRequirements[c.ID]})
				}
			}
			view := planview.New(m.deps.ctx, m.deps.application.Plan, getplan.Query{
				Requirements: reqs, TargetOS: m.targetOS, TargetGame: m.targetGame, ModularBase: m.engine != "",
			})
			return m.switchTo(screenConfirm, view), view.Init()
		}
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
		for i, c := range msg.Components {
			if !msg.Selected[i] || c.ID != "amxmodx" || c.CatalogID != "" {
				continue
			}
			var reqs []entity.VersionRequirement
			for i, c := range msg.Components {
				if msg.Selected[i] {
					reqs = append(reqs, entity.VersionRequirement{ID: c.ID, Version: m.versionRequirements[c.ID]})
				}
			}
			view := planview.New(m.deps.ctx, m.deps.application.Plan, getplan.Query{Requirements: reqs, TargetOS: m.targetOS})
			return m.switchTo(screenConfirm, view), view.Init()
		}
		c := confirm.New(m.deps.ctx, m.deps.application.GetRelease, msg.Components, msg.Selected, m.targetOS, m.versionRequirements)
		return m.switchTo(screenConfirm, c), c.Init()

	case shared.ServerGameCancelledMsg:
		if m.wizard {
			return m.switchTo(screenOS, ostarget.NewWizard(m.targetOS)), nil
		}
		return m.legacySelection(m.components, m.selected), nil

	case shared.ServerGameConfirmedMsg:
		m.targetGame = msg.Game
		if m.wizard {
			return m.engineScreen(), nil
		}
		c := confirm.New(m.deps.ctx, m.deps.application.GetRelease, m.components, m.selected, m.targetOS, m.versionRequirements)
		return m.switchTo(screenConfirm, c), c.Init()

	case shared.ServerEngineCancelledMsg:
		return m.gameScreen(), nil

	case shared.ServerEngineConfirmedMsg:
		m.engine = msg.Engine
		m.selected = make(map[int]bool)
		m.versionRequirements = make(map[string]string)
		return m.addonScreen(), nil

	case shared.PlanConfirmedMsg:
		d := download.NewPlanned(m.deps.ctx, m.deps.application.Download, msg.Plan, m.targetOS, m.targetGame, m.layout.Body, m.outputPath)
		return m.switchTo(screenDownload, d), d.Init()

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
		if m.wizard {
			return m.addonScreen(), nil
		}
		return m.legacySelection(m.components, m.selected), nil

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
		// Only the visible screen body owns pointer input. Translate from the
		// actual content origin, not from the wider terminal body: the framed
		// content is centered on wide terminals.
		if me, ok := msg.(tea.MouseMsg); ok {
			if m.terminalTooSmall {
				return m, nil
			}
			content := m.layout.Content
			me.X -= content.X
			me.Y -= content.Y
			if me.X < 0 || me.X >= content.Width || me.Y < 0 || me.Y >= content.Height {
				return m, nil
			}
			msg = me
		}
		nm, cmd := m.screen.Update(msg)
		m.screen = nm
		return m, cmd
	}
}

func (m model) legacySelection(components []entity.Component, selected map[int]bool) model {
	reasons := make(map[int]string)
	for i, c := range components {
		if c.IsServerBase() {
			reasons[i] = "A clean server needs one OS. Press Esc to choose it."
			delete(selected, i)
		}
	}
	sel := selection.New(components, selected, m.versionRequirements).WithTarget("Download add-on archives for all platforms", reasons, false)
	return m.switchTo(screenSelect, sel)
}

func (m model) gameScreen() model {
	return m.switchTo(screenGame, ostarget.NewGames(m.deps.application.Catalog.Games(), "Choose the game; engine and add-on choices are checked for it."))
}

func (m model) target() entity.Target {
	return entity.Target{Game: m.targetGame, Platform: m.targetOS}
}

func (m model) engineRequirements() []entity.VersionRequirement {
	if m.engine == "" {
		return nil
	}
	reqs, _ := m.engine.EngineRequirements(m.target())
	return reqs
}

func (m model) engineScreen() model {
	options := []ostarget.EngineOption{
		{Label: "HLDS · current Steam branch", Engine: entity.EnginePublic},
		{Label: "HLDS · Steam Legacy", Engine: entity.EngineLegacy},
		{Label: "ReHLDS · on Steam Legacy", Engine: entity.EngineReHLDS},
		{Label: "Existing server · add-ons only"},
	}
	for i, o := range options {
		if o.Engine == "" {
			continue
		}
		reqs, err := o.Engine.EngineRequirements(m.target())
		if err == nil {
			_, err = m.deps.application.Resolve.Handle(m.deps.ctx, resolve.Query{Requirements: reqs, Target: m.target()})
		}
		if err != nil {
			options[i].DisabledReason = "not available for this game in the catalog"
		}
	}
	return m.switchTo(screenEngine, ostarget.NewEngines(options, m.targetGame.DisplayName()+" · "+string(m.targetOS)))
}

func (m model) isEngineComponent(c entity.Component) bool {
	return c.IsServerBase() || (m.engine != "" && c.ID == "rehlds")
}

func (m model) addonScreen() model {
	reasons := make(map[int]string)
	base := m.engineRequirements()
	for i, c := range m.components {
		switch {
		case m.isEngineComponent(c):
			reasons[i] = "Engine or base: use the previous step."
		case !c.CompatibleWithTarget(m.target()):
			reasons[i] = c.IncompatibleReason(m.target(), entity.GameNames(m.deps.application.Catalog.Games()))
		default:
			reqs := append(append([]entity.VersionRequirement{}, base...), entity.VersionRequirement{ID: c.ID, Version: m.versionRequirements[c.ID]})
			r, err := m.deps.application.Resolve.Handle(m.deps.ctx, resolve.Query{Requirements: reqs, Target: m.target()})
			if err != nil {
				reasons[i] = err.Error()
			} else if m.engine == entity.EngineLegacy {
				if _, replaced := r.Components["rehlds"]; replaced {
					reasons[i] = "Requires ReHLDS; choose ReHLDS in the engine step."
				}
			}
		}
		if reasons[i] != "" {
			delete(m.selected, i)
		}
	}
	choice := "Existing server"
	switch m.engine {
	case entity.EnginePublic:
		choice = "HLDS public"
	case entity.EngineLegacy:
		choice = "HLDS Steam Legacy"
	case entity.EngineReHLDS:
		choice = "ReHLDS on Steam Legacy"
	}
	sel := selection.New(m.components, m.selected, m.versionRequirements).WithTarget(m.targetGame.DisplayName()+" · "+string(m.targetOS)+" · "+choice, reasons, m.engine != "")
	return m.switchTo(screenSelect, sel)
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
	case screenGame:
		return shared.SubtitleStyle.Render("Select game")
	case screenEngine:
		return shared.SubtitleStyle.Render("Select engine")
	case screenSelect:
		return shared.SubtitleStyle.Render("Select components")
	case screenVersion:
		return shared.SubtitleStyle.Render("Select version")
	case screenConfirm:
		if m.wizard {
			return shared.SubtitleStyle.Render("Review install plan")
		}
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
		{"2", "Game", m.cur == screenGame},
		{"3", "Engine", m.cur == screenEngine},
		{"4", "Add-ons", m.cur == screenSelect || m.cur == screenVersion},
		{"5", "Plan", m.cur == screenConfirm},
		{"6", "Install", m.cur == screenDownload},
		{"7", "Done", m.cur == screenDone},
	}

	cells := make([]string, 0, len(steps))
	for _, s := range steps {
		style := shared.TabInactiveStyle
		if s.active {
			style = shared.TabActiveStyle
		}
		// The tab cells carry their own horizontal padding via the tab
		// styles, so the label itself stays compact to keep all step labels
		// within the minimum supported width (minTerminalWidth).
		label := s.label
		if m.layout.Content.Width >= 100 {
			label = fmt.Sprintf("%s · %s", s.num, s.label)
		}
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
