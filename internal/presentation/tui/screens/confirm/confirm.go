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
// selected component source in parallel so the user can verify the exact
// versions before the download starts.
type Model struct {
	ctx        context.Context
	getRelease *getrelease.Handler

	components          []entity.Component
	selected            map[int]bool
	targetOS            entity.OS
	versionRequirements map[string]string

	resolving  bool
	releases   map[string]entity.Release
	resolveErr error

	spinner  spinner.Model
	help     help.Model
	showHelp bool

	viewport shared.Rect
	content  shared.Rect
}

func New(ctx context.Context, getRelease *getrelease.Handler, components []entity.Component, selected map[int]bool, targetOS entity.OS, versionRequirements map[string]string) Model {
	if ctx == nil {
		ctx = context.Background()
	}
	if versionRequirements == nil {
		versionRequirements = make(map[string]string)
	}
	sp := spinner.New(
		spinner.WithSpinner(spinner.MiniDot),
		spinner.WithStyle(lipgloss.NewStyle().Foreground(shared.Accent)),
	)
	return Model{
		ctx:                 ctx,
		getRelease:          getRelease,
		components:          components,
		selected:            selected,
		targetOS:            targetOS,
		versionRequirements: versionRequirements,
		resolving:           true,
		spinner:             sp,
		help:                help.New(),
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.resolveReleases(m.sourceRows()))
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case shared.ViewportMsg:
		m.viewport = msg.Viewport
		m.content = msg.Content
		m.help.Width = m.content.Width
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
					return shared.DownloadRequestedMsg{Components: m.selectedComponents(), Releases: m.releases, TargetOS: m.targetOS, VersionRequirements: m.versionRequirements}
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

	b.WriteString(shared.ComponentTable(m.content.Width, m.componentRows()))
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

// resolveReleases resolves the latest release for every active source of the
// selected components in parallel so the confirm screen can show the exact
// versions before the download.
func (m Model) resolveReleases(rows []shared.SourceRow) tea.Cmd {
	return func() tea.Msg {
		results := make([]entity.Release, len(rows))
		g, ctx := errgroup.WithContext(m.ctx)
		for i, r := range rows {
			i, r := i, r
			g.Go(func() error {
				version := m.versionRequirements[r.Component.ID]
				rel, err := m.getRelease.Handle(ctx, getrelease.Query{Component: r.Component, Source: r.Source, Version: version})
				results[i] = rel
				return err
			})
		}
		err := g.Wait()

		releases := make(map[string]entity.Release, len(rows))
		for i, r := range rows {
			releases[r.Key()] = results[i]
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
	rows := make([][]string, 0, len(m.sourceRows()))
	for _, r := range m.sourceRows() {
		status := shared.MutedStyle.Render("Ready")
		if m.resolving {
			status = m.spinner.View() + " Resolving..."
		} else {
			status = m.actionStatus(r.Component)
		}
		rows = append(rows, []string{r.Label(), m.releaseTag(r.Key()), status})
	}
	return rows
}

// sourceRows returns the selected components expanded into per-source rows for
// the target OS.
func (m Model) sourceRows() []shared.SourceRow {
	return shared.ActiveSourceRows(m.selectedComponents(), m.targetOS)
}

func (m Model) actionStatus(c entity.Component) string {
	if len(c.InstallPlan) == 0 {
		return shared.MutedStyle.Render("Ready")
	}
	parts := make([]string, 0, 2)
	if c.InstallPlan.HasNonPatchOps() {
		parts = append(parts, "install")
	}
	if c.InstallPlan.HasOps(entity.OpPatch) {
		parts = append(parts, "patch")
	}
	return shared.MutedStyle.Render(fmt.Sprintf("Ready (%s)", strings.Join(parts, "+")))
}

func (m Model) releaseTag(key string) string {
	if rel, ok := m.releases[key]; ok {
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

// selectedComponents returns the selected components in catalog order.
func (m Model) selectedComponents() []entity.Component {
	out := make([]entity.Component, 0, len(m.components))
	for i, c := range m.components {
		if m.selected[i] {
			out = append(out, c)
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
