package tui

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
	"golang.org/x/sync/errgroup"
)

// releasesResolvedMsg carries the releases resolved on the confirm screen.
type releasesResolvedMsg struct {
	releases map[string]entity.Release
	err      error
}

// resolveReleases resolves the latest release for every component in parallel
// so the confirm screen can show the exact versions before the download.
func (m model) resolveReleases(components []entity.Component) tea.Cmd {
	return func() tea.Msg {
		results := make([]entity.Release, len(components))
		g, ctx := errgroup.WithContext(m.ctx)
		for i, c := range components {
			i, c := i, c
			g.Go(func() error {
				rel, err := m.application.GetRelease.Handle(ctx, getrelease.Query{Component: c})
				results[i] = rel
				return err
			})
		}
		err := g.Wait()

		releases := make(map[string]entity.Release, len(components))
		for i, c := range components {
			releases[c.ID] = results[i]
		}
		return releasesResolvedMsg{releases: releases, err: err}
	}
}

// spinnerActive reports whether the animated spinner should keep running.
func (m model) spinnerActive() bool {
	return m.screen == screenDownload || (m.screen == screenConfirm && m.resolving)
}

// canDownload reports whether confirmed versions are ready and the download
// may start.
func (m model) canDownload() bool {
	return !m.resolving && m.resolveErr == nil && len(m.releases) > 0
}

// progressMsg carries a single reporter update for a component download.
type progressMsg struct {
	componentID string
	percent     float64
	status      string
	downloaded  int64
	total       int64
}

// downloadFinishedMsg signals the end of the whole download run.
type downloadFinishedMsg struct {
	results []download.Result
	err     error
}

// componentProgress tracks the live state of a single component download.
type componentProgress struct {
	progress   progress.Model
	status     string
	downloaded int64
	total      int64
	speed      float64
	lastAt     time.Time
	lastBytes  int64
}

const (
	springFrequency = 8.0
	springDamping   = 0.5
)

func newProgressModel(width int) progress.Model {
	if width < 10 {
		width = 10
	}
	return progress.New(
		progress.WithScaledGradient(accentLight, secondaryHex),
		progress.WithWidth(width),
		progress.WithSpringOptions(springFrequency, springDamping),
	)
}

func (m model) progressBarWidth() int {
	if w := m.width - 8; w >= 10 {
		return w
	}
	return 40
}

// startDownload switches to the download screen and kicks off the goroutine
// that drives the parallel download with a progress reporter.
func (m model) startDownload(components []entity.Component) (tea.Model, tea.Cmd) {
	slog.Info("starting download", "components", componentIDs(components))
	m.screen = screenDownload
	m.lastComponents = components
	m.downloads = make(map[string]*componentProgress, len(components))
	m.order = componentIDs(components)
	m.results = nil
	m.err = nil
	m.overall = newProgressModel(m.progressBarWidth())
	m.overallTarget = 0

	if m.cancelDownload != nil {
		m.cancelDownload()
	}
	var ctx context.Context
	ctx, m.cancelDownload = context.WithCancel(m.ctx)

	for _, c := range components {
		m.downloads[c.ID] = &componentProgress{
			progress: newProgressModel(m.progressBarWidth()),
			status:   "resolving release...",
		}
	}

	ch := make(chan tea.Msg, len(components)*16+1)
	m.downloadCh = ch
	handler := m.application.Download

	go func() {
		reporter := func(id string, downloaded, total int64) {
			select {
			case ch <- progressMsg{
				componentID: id,
				percent:     percentOf(downloaded, total),
				status:      bytesStatus(downloaded, total),
				downloaded:  downloaded,
				total:       total,
			}:
			case <-ctx.Done():
			}
		}

		results, err := handler.Handle(ctx, download.Command{
			Components: components,
			Reporter:   reporter,
		})

		// Always deliver the completion message, even after cancellation, so the
		// TUI never gets stuck on the "Cancelling downloads..." screen.
		slog.Debug("download goroutine finished", "err", err, "results", len(results))
		ch <- downloadFinishedMsg{results: results, err: err}
	}()

	return m, tea.Batch(m.spinner.Tick, waitDownloadMsg(ch))
}

// updateProgress applies a reporter update and re-targets the spring animation.
func (m model) updateProgress(msg progressMsg) (tea.Model, tea.Cmd) {
	cp, ok := m.downloads[msg.componentID]
	if !ok {
		return m, nil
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
		"component", msg.componentID,
		"percent", msg.percent,
		"downloaded", msg.downloaded,
		"total", msg.total,
	)

	cmds := []tea.Cmd{cp.progress.SetPercent(msg.percent)}
	if target := m.overallPercent(); target != m.overallTarget {
		m.overallTarget = target
		cmds = append(cmds, m.overall.SetPercent(target))
	}
	// Keep draining the download channel: waitDownloadMsg is a one-shot cmd,
	// so it must be re-armed on every message or the channel fills up, the
	// reporter blocks, and downloads (and completion) stall forever.
	cmds = append(cmds, waitDownloadMsg(m.downloadCh))
	return m, tea.Batch(cmds...)
}

// updateProgressFrame advances every spring-driven progress bar one frame.
func (m model) updateProgressFrame(msg progress.FrameMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	for _, cp := range m.downloads {
		np, cmd := cp.progress.Update(msg)
		cp.progress = np.(progress.Model)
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

// overallPercent returns the aggregate target percentage across components.
func (m model) overallPercent() float64 {
	if len(m.downloads) == 0 {
		return 0
	}
	var sum float64
	for _, cp := range m.downloads {
		sum += cp.progress.Percent()
	}
	return sum / float64(len(m.downloads))
}

func (m model) downloadsDoneCount() int {
	var n int
	for _, cp := range m.downloads {
		if cp.total > 0 && cp.downloaded >= cp.total {
			n++
		}
	}
	return n
}

func (m model) componentName(id string) string {
	for _, c := range m.components {
		if c.ID == id {
			return c.Name
		}
	}
	return id
}

func (m model) componentMarker(cp *componentProgress) string {
	if cp.total > 0 && cp.downloaded >= cp.total {
		return successStyle.Render("✓")
	}
	return m.spinner.View()
}

func percentOf(downloaded, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(downloaded) / float64(total)
}

func bytesStatus(downloaded, total int64) string {
	if total > 0 {
		return fmt.Sprintf("%s / %s", formatBytes(downloaded), formatBytes(total))
	}
	return formatBytes(downloaded)
}

func componentIDs(components []entity.Component) []string {
	ids := make([]string, 0, len(components))
	for _, c := range components {
		ids = append(ids, c.ID)
	}
	return ids
}

func waitDownloadMsg(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}
