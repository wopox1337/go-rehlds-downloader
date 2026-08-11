package confirm

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getrelease"
	"golang.org/x/sync/errgroup"
)

// Model is the confirm screen: it resolves the latest release for every
// selected component in parallel so the user can verify the exact versions
// before the download starts.
type Model struct {
	ctx        context.Context
	getRelease *getrelease.Handler

	components []entity.Component
	selected   map[int]bool
	outputPath string

	resolving  bool
	releases   map[string]entity.Release
	resolveErr error

	spinner  spinner.Model
	help     help.Model
	showHelp bool

	width  int
	height int
}

func New(ctx context.Context, getRelease *getrelease.Handler, components []entity.Component, selected map[int]bool, outputPath string) Model {
	if ctx == nil {
		ctx = context.Background()
	}
	sp := spinner.New(
		spinner.WithSpinner(spinner.MiniDot),
		spinner.WithStyle(lipgloss.NewStyle().Foreground(shared.Accent)),
	)
	return Model{
		ctx:        ctx,
		getRelease: getRelease,
		components: components,
		selected:   selected,
		outputPath: outputPath,
		resolving:  true,
		spinner:    sp,
		help:       help.New(),
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.resolveReleases(m.selectedComponents()))
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.help.Width = m.width
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, shared.Keys.Quit):
			return m, shared.Quit()
		case key.Matches(msg, shared.Keys.Back):
			slog.Debug("going back to selection")
			return m, func() tea.Msg {
				return shared.BackMsg{Components: m.components, Selected: m.selected}
			}
		case key.Matches(msg, shared.Keys.Help):
			return m.toggleHelp(), nil
		case key.Matches(msg, shared.Keys.Start):
			if m.canDownload() {
				return m, func() tea.Msg {
					return shared.DownloadRequestedMsg{Components: m.selectedComponents(), Releases: m.releases}
				}
			}
		}
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		if !m.resolving {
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
	}
	return m, nil
}

func (m Model) View() string {
	var b strings.Builder

	selected := m.selectedComponents()
	if len(selected) == 0 {
		b.WriteString(shared.MutedStyle.Render("Nothing selected — go back and pick at least one component."))
		b.WriteString("\n\n")
		b.WriteString(m.helpView())
		return b.String()
	}

	b.WriteString(shared.ComponentTable(m.width, m.componentRows()))
	b.WriteString("\n\n")

	if m.resolveErr != nil {
		b.WriteString(shared.ErrBoxStyle.Render("✗ " + m.resolveErr.Error()))
		b.WriteString("\n\n")
		b.WriteString(shared.MutedStyle.Render("Could not resolve versions — press esc to go back and retry"))
		b.WriteString("\n\n")
		b.WriteString(m.helpView())
		return b.String()
	}

	if m.resolving {
		b.WriteString(shared.MutedStyle.Render(m.spinner.View() + " Resolving latest versions..."))
		b.WriteString("\n\n")
	}

	b.WriteString(m.statusBarView())
	b.WriteString("\n\n")
	b.WriteString(m.helpView())

	return b.String()
}

// releasesResolvedMsg carries the releases resolved on the confirm screen.
type releasesResolvedMsg struct {
	releases map[string]entity.Release
	err      error
}

// resolveReleases resolves the latest release for every component in parallel
// so the confirm screen can show the exact versions before the download.
func (m Model) resolveReleases(components []entity.Component) tea.Cmd {
	return func() tea.Msg {
		results := make([]entity.Release, len(components))
		g, ctx := errgroup.WithContext(m.ctx)
		for i, c := range components {
			i, c := i, c
			g.Go(func() error {
				rel, err := m.getRelease.Handle(ctx, getrelease.Query{Component: c})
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

// canDownload reports whether confirmed versions are ready and the download
// may start.
func (m Model) canDownload() bool {
	return !m.resolving && m.resolveErr == nil && len(m.releases) > 0
}

func (m Model) componentRows() [][]string {
	rows := make([][]string, 0, m.selectedCount())
	for _, c := range m.selectedComponents() {
		status := shared.MutedStyle.Render("Ready")
		if m.resolving {
			status = m.spinner.View() + " Resolving..."
		}
		rows = append(rows, []string{c.Name, m.releaseTag(c.ID), status})
	}
	return rows
}

func (m Model) releaseTag(id string) string {
	if rel, ok := m.releases[id]; ok {
		return rel.TagName
	}
	return "-"
}

func (m Model) selectedCount() int {
	n := 0
	for i := range m.components {
		if m.selected[i] {
			n++
		}
	}
	return n
}

// selectedComponents returns the selected components with the output path set.
func (m Model) selectedComponents() []entity.Component {
	out := make([]entity.Component, 0, len(m.components))
	for i, c := range m.components {
		if m.selected[i] {
			comp := c
			comp.DownloadPath = m.outputPath
			out = append(out, comp)
		}
	}
	return out
}

func (m Model) statusBarView() string {
	return shared.StatusBarStyle.Render(fmt.Sprintf(
		" %d/%d selected",
		m.selectedCount(),
		len(m.components),
	))
}

func (m Model) helpView() string {
	if m.resolving {
		return m.help.View(shared.BindingList{shared.Keys.Back, shared.Keys.Quit})
	}
	start := shared.Keys.Start
	start.SetHelp("enter", "download")
	return m.help.View(shared.BindingList{shared.Keys.Back, start, shared.Keys.Quit})
}

func (m Model) toggleHelp() Model {
	m.showHelp = !m.showHelp
	m.help.ShowAll = m.showHelp
	return m
}
