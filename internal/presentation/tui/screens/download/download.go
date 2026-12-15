package download

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
	downloadcmd "github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
)

const (
	springFrequency = 8.0
	springDamping   = 0.5
)

// Model is the download screen: it streams per-source progress reported by
// the download use case (one row per component source, so multi-archive
// components expand into several rows) and renders the aggregate overall bar.
type Model struct {
	ctx        context.Context
	handler    *downloadcmd.Handler
	components []entity.Component
	releases   map[string]entity.Release
	targetOS   entity.OS
	targetGame entity.Game
	outputDir  string
	rows       []shared.SourceRow

	versionRequirements map[string]string
	plan                *entity.DownloadPlan

	downloads     map[string]componentProgress
	order         []string
	overall       progress.Model
	overallTarget float64

	downloadCh chan tea.Msg
	cancel     context.CancelFunc
	cancelling bool

	downloadStart time.Time

	scroll shared.Scroll

	viewport shared.Rect
	content  shared.Rect
}

// New creates the download screen. viewport is the root-owned body viewport
// the progress bars are sized against before the first ViewportMsg.
func New(ctx context.Context, handler *downloadcmd.Handler, components []entity.Component, releases map[string]entity.Release, targetOS entity.OS, viewport shared.Rect, outputDir string, versionRequirements map[string]string, selectedGame ...entity.Game) Model {
	var targetGame entity.Game
	if len(selectedGame) > 0 {
		targetGame = selectedGame[0]
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if versionRequirements == nil {
		versionRequirements = make(map[string]string)
	}
	ctx, cancel := context.WithCancel(ctx)

	rows := shared.ActiveSourceRows(components, targetOS)
	order := make([]string, 0, len(rows))
	downloads := make(map[string]componentProgress, len(rows))
	for _, r := range rows {
		key := r.Key()
		order = append(order, key)
		downloads[key] = componentProgress{progress: newProgressModel(shared.StatusBarWidth(viewport.Width))}
	}

	return Model{
		ctx:                 ctx,
		handler:             handler,
		components:          components,
		releases:            releases,
		targetOS:            targetOS,
		targetGame:          targetGame,
		outputDir:           outputDir,
		rows:                rows,
		versionRequirements: versionRequirements,
		downloads:           downloads,
		order:               order,
		overall:             newProgressModel(shared.ProgressBarWidth(viewport.Width)),
		downloadCh:          make(chan tea.Msg, len(rows)*16+1),
		cancel:              cancel,
		downloadStart:       time.Now(),
		viewport:            viewport,
		scroll:              shared.NewScroll(shared.UnboundedRows),
	}
}

// NewPlanned initializes the progress rows from the exact selected archive set,
// including independent server layers and transitive dependencies.
func NewPlanned(ctx context.Context, handler *downloadcmd.Handler, plan entity.DownloadPlan, platform entity.OS, game entity.Game, viewport shared.Rect, outputDir string) Model {
	var components []entity.Component
	for _, cp := range plan.Components {
		components = append(components, cp.Component)
	}
	m := New(ctx, handler, components, nil, platform, viewport, outputDir, nil, game)
	m.plan = &plan
	m.rows, m.order = nil, nil
	m.downloads = make(map[string]componentProgress)
	m.releases = make(map[string]entity.Release)
	for _, cp := range plan.Components {
		for _, a := range cp.Artifacts {
			row := shared.SourceRow{Component: cp.Component, Source: a.Source}
			m.rows = append(m.rows, row)
			m.order = append(m.order, row.Key())
			m.releases[row.Key()] = entity.Release{TagName: a.Version}
			m.downloads[row.Key()] = componentProgress{progress: newProgressModel(shared.StatusBarWidth(viewport.Width))}
		}
	}
	return m
}

// Init starts the download goroutine as a command; the goroutine drives the
// parallel download with a progress reporter that streams messages.
func (m Model) Init() tea.Cmd {
	return downloadPlanCmd(m.ctx, m.handler, m.components, m.targetOS, m.outputDir, m.downloadCh, m.downloadStart, m.versionRequirements, m.plan, m.targetGame)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case shared.ViewportMsg:
		m.viewport = msg.Viewport
		m.content = msg.Content
		m.overall.Width = shared.ProgressBarWidth(m.content.Width)
		for id, cp := range m.downloads {
			cp.progress.Width = shared.StatusBarWidth(m.content.Width)
			m.downloads[id] = cp
		}
		m = m.refit()
	case tea.MouseMsg:
		return m.updateMouse(msg), nil
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, shared.Keys.Quit):
			slog.Info("user requested download cancellation")
			if m.cancel != nil {
				m.cancel()
			}
			m.cancelling = true
		case key.Matches(msg, shared.Keys.Up):
			m.scroll = m.scroll.MoveUp()
		case key.Matches(msg, shared.Keys.Down):
			m.scroll = m.scroll.MoveDown(len(m.componentRows()))
		}
	case progressMsg:
		return m.updateProgress(msg)
	case progress.FrameMsg:
		return m.updateProgressFrame(msg)
	}
	return m, nil
}

func (m Model) View() string {
	var b strings.Builder

	doneCount := m.downloadsDoneCount()
	totalCount := len(m.downloads)
	b.WriteString(fmt.Sprintf("%d/%d complete", doneCount, totalCount))
	b.WriteString("\n")
	b.WriteString(m.overall.View())
	b.WriteString("\n\n")

	rows := m.componentRows()
	m = m.refit()
	b.WriteString(shared.ComponentTable(m.content.Width, m.scroll.WindowRows(rows)))
	if hint := m.scroll.Hint(len(rows)); hint != "" {
		b.WriteString(hint)
		b.WriteString("\n")
	}
	b.WriteString("\n")

	b.WriteString(m.cancelView())

	return b.String()
}

// progressMsg carries a single reporter update for a component source download.
type progressMsg struct {
	componentID string
	percent     float64
	downloaded  int64
	total       int64
	status      string
}

// FinishedMsg signals the end of the whole download run; the router turns it
// into the done screen.
type FinishedMsg struct {
	Results    []downloadcmd.Result
	Err        error
	Components []entity.Component
	Duration   time.Duration
}

// componentProgress tracks the live state of a single component source download.
type componentProgress struct {
	progress   progress.Model
	downloaded int64
	total      int64
	speed      float64
	lastAt     time.Time
	lastBytes  int64
	status     string
}

func newProgressModel(width int) progress.Model {
	if width < 10 {
		width = 10
	}
	return progress.New(
		progress.WithScaledGradient(shared.AccentLight, shared.SecondaryHex),
		progress.WithWidth(width),
		progress.WithSpringOptions(springFrequency, springDamping),
	)
}

// startDownloadCmd launches the download in a goroutine and returns the first
// message from the progress channel; every progress update re-arms
// drainDownloadCmd so the channel keeps being drained.
func startDownloadCmd(ctx context.Context, handler *downloadcmd.Handler, components []entity.Component, targetOS entity.OS, outputDir string, ch chan tea.Msg, start time.Time, versionRequirements map[string]string, selectedGame ...entity.Game) tea.Cmd {
	return downloadPlanCmd(ctx, handler, components, targetOS, outputDir, ch, start, versionRequirements, nil, selectedGame...)
}

func downloadPlanCmd(ctx context.Context, handler *downloadcmd.Handler, components []entity.Component, targetOS entity.OS, outputDir string, ch chan tea.Msg, start time.Time, versionRequirements map[string]string, plan *entity.DownloadPlan, selectedGame ...entity.Game) tea.Cmd {
	var targetGame entity.Game
	if len(selectedGame) > 0 {
		targetGame = selectedGame[0]
	}
	return func() tea.Msg {
		go func() {
			reporter := func(sourceID string, downloaded, total int64, status string) {
				select {
				case ch <- progressMsg{
					componentID: sourceID,
					percent:     shared.PercentOf(downloaded, total),
					downloaded:  downloaded,
					total:       total,
					status:      status,
				}:
				case <-ctx.Done():
				}
			}

			cmd := downloadcmd.Command{
				TargetOS:   targetOS,
				TargetGame: targetGame,
				Reporter:   reporter,
				OutputDir:  outputDir,
			}
			reqs := toVersionRequirements(components, versionRequirements)
			hasPins := false
			for _, r := range reqs {
				if r.Version != "" {
					hasPins = true
					break
				}
			}
			if hasPins {
				cmd.Requirements = reqs
			} else {
				cmd.Components = components
			}
			var results []downloadcmd.Result
			var err error
			if plan != nil {
				results, err = handler.HandlePlan(ctx, cmd, *plan)
			} else {
				results, err = handler.Handle(ctx, cmd)
			}

			// Always deliver the completion message, even after cancellation, so
			// the TUI never gets stuck on the "Cancelling downloads..." screen.
			slog.Debug("download goroutine finished", "err", err, "results", len(results))
			ch <- FinishedMsg{Results: results, Err: err, Components: components, Duration: time.Since(start)}
		}()

		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

// drainDownloadCmd reads the next message from the download channel. It is a
// one-shot cmd, so it must be re-armed on every message or the channel fills
// up, the reporter blocks, and downloads (and completion) stall forever.
func drainDownloadCmd(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

// updateProgress applies a reporter update and re-targets the spring animation.
func (m Model) updateProgress(msg progressMsg) (tea.Model, tea.Cmd) {
	cp, ok := m.downloads[msg.componentID]
	if !ok {
		return m, drainDownloadCmd(m.downloadCh)
	}

	now := time.Now()
	if !cp.lastAt.IsZero() {
		if dt := now.Sub(cp.lastAt).Seconds(); dt > 0 {
			cp.speed = float64(msg.downloaded-cp.lastBytes) / dt
		}
	}
	cp.lastAt = now
	cp.lastBytes = msg.downloaded
	cp.downloaded = msg.downloaded
	cp.total = msg.total
	cp.status = msg.status

	slog.Debug("progress update",
		"source", msg.componentID,
		"percent", msg.percent,
		"downloaded", msg.downloaded,
		"total", msg.total,
	)

	cmd := cp.progress.SetPercent(msg.percent)

	m = m.copyDownloads()
	m.downloads[msg.componentID] = cp

	cmds := []tea.Cmd{cmd}
	if target := m.overallPercent(); target != m.overallTarget {
		m.overallTarget = target
		cmds = append(cmds, m.overall.SetPercent(target))
	}
	cmds = append(cmds, drainDownloadCmd(m.downloadCh))
	return m, tea.Batch(cmds...)
}

// updateProgressFrame advances every spring-driven progress bar one frame.
func (m Model) updateProgressFrame(msg progress.FrameMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	m = m.copyDownloads()
	for id, cp := range m.downloads {
		np, cmd := cp.progress.Update(msg)
		cp.progress = np.(progress.Model)
		m.downloads[id] = cp
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	np, cmd := m.overall.Update(msg)
	m.overall = np.(progress.Model)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

// copyDownloads returns a copy of m with a fresh downloads map so updates keep
// the value semantics of The Elm Architecture (no shared mutable state between
// successive model snapshots).
func (m Model) copyDownloads() Model {
	nd := make(map[string]componentProgress, len(m.downloads))
	for id, cp := range m.downloads {
		nd[id] = cp
	}
	m.downloads = nd
	return m
}

// overallPercent returns the aggregate target percentage across sources.
func (m Model) overallPercent() float64 {
	if len(m.downloads) == 0 {
		return 0
	}
	var sum float64
	for _, cp := range m.downloads {
		sum += cp.progress.Percent()
	}
	return sum / float64(len(m.downloads))
}

func (m Model) downloadsDoneCount() int {
	var n int
	for _, cp := range m.downloads {
		if cp.total > 0 && cp.downloaded >= cp.total {
			n++
		}
	}
	return n
}

func (m Model) componentRows() [][]string {
	rows := make([][]string, 0, len(m.order))
	for _, key := range m.order {
		cp, ok := m.downloads[key]
		if !ok {
			continue
		}
		rows = append(rows, []string{m.sourceLabel(key), m.releaseTag(key), m.downloadStatus(cp)})
	}
	return rows
}

func (m Model) sourceLabel(key string) string {
	for _, r := range m.rows {
		if r.Key() == key {
			return r.Label()
		}
	}
	return key
}

func (m Model) releaseTag(key string) string {
	if rel, ok := m.releases[key]; ok {
		return rel.TagName
	}
	return "-"
}

func (m Model) downloadStatus(cp componentProgress) string {
	if cp.status != "" {
		return cp.status
	}
	status := cp.progress.View()
	if cp.speed > 0 {
		status += fmt.Sprintf(" · %s/s", shared.FormatBytes(int64(cp.speed)))
	}
	return status
}

// refit sizes the scroll window against the enforced content height using the
// component-table rows' wrapping-aware heights plus the surrounding chrome, so
// the screen fits and the scroll hint stays visible instead of being clipped.
func (m Model) refit() Model {
	if m.content.Height > 0 {
		rows := m.componentRows()
		m.scroll = m.scroll.FitHeights(
			shared.ComponentRowHeights(rows, m.content.Width),
			m.content.Height,
			m.outsideRows(),
		)
	}
	return m
}

// outsideRows measures, at the content width, the terminal rows the component
// table and scroll hint share with the surrounding chrome: the progress
// summary, the table header and the cancel line.
func (m Model) outsideRows() int {
	var chrome strings.Builder
	doneCount := m.downloadsDoneCount()
	totalCount := len(m.downloads)
	chrome.WriteString(fmt.Sprintf("%d/%d complete", doneCount, totalCount))
	chrome.WriteString("\n")
	chrome.WriteString(m.overall.View())
	chrome.WriteString("\n\n")
	chrome.WriteString(m.cancelView())
	chrome.WriteString("\n")
	return shared.TableHeaderRows + shared.RenderHeight(chrome.String(), m.content.Width)
}

// cancelView is the single status line under the table.
func (m Model) cancelView() string {
	if m.cancelling {
		return shared.MutedStyle.Render("Cancelling downloads...")
	}
	return shared.MutedStyle.Render("Press q/ctrl+c to cancel")
}

// updateMouse routes mouse events: the wheel scrolls the component list.
func (m Model) updateMouse(msg tea.MouseMsg) Model {
	switch msg.Type {
	case tea.MouseWheelUp:
		m.scroll = m.scroll.MoveUp()
	case tea.MouseWheelDown:
		m.scroll = m.scroll.MoveDown(len(m.componentRows()))
	}
	return m
}

// toVersionRequirements builds the entity.VersionRequirement slice from the
// full selected component list and the version pins map. Every selected
// component is included so the resolver can resolve the full dependency graph;
// unpinned components get an empty version (latest).
func toVersionRequirements(components []entity.Component, pins map[string]string) []entity.VersionRequirement {
	reqs := make([]entity.VersionRequirement, 0, len(components))
	for _, c := range components {
		reqs = append(reqs, entity.VersionRequirement{ID: c.ID, Version: pins[c.ID]})
	}
	return reqs
}
