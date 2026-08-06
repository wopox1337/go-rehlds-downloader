package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/progress"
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

// Run starts the interactive TUI.
func Run(ctx context.Context, application *app.Application) error {
	m := newModel(ctx, application)
	p := tea.NewProgram(m, tea.WithContext(ctx))
	_, err := p.Run()
	return err
}

type model struct {
	ctx         context.Context
	application *app.Application

	screen      screen
	components  []entity.Component
	cursor      int
	selected    map[int]bool
	outputPath  string

	progress    map[string]progress.Model
	percent     map[string]float64
	status      map[string]string
	downloadCh  chan tea.Msg
	err         error
	results     []download.Result
	quitting    bool
	width       int
}

func newModel(ctx context.Context, application *app.Application) model {
	components := application.Catalog.Handle(listcomponents.Query{})
	selected := make(map[int]bool, len(components))

	return model{
		ctx:         ctx,
		application: application,
		screen:      screenSelect,
		components:  components,
		selected:    selected,
		outputPath:  application.DefaultOutPath,
		progress:    make(map[string]progress.Model),
		percent:     make(map[string]float64),
		status:      make(map[string]string),
	}
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		return m, nil

	case tea.KeyMsg:
		if m.quitting {
			return m, tea.Quit
		}

		switch m.screen {
		case screenSelect:
			return m.updateSelect(msg)
		case screenDone:
			switch msg.String() {
			case "q", "esc", "enter", "ctrl+c":
				return m, tea.Quit
			}
		}

	case progressMsg:
		m.percent[msg.componentID] = msg.percent
		m.status[msg.componentID] = msg.status
		return m, waitDownloadMsg(m.downloadCh)

	case downloadFinishedMsg:
		m.screen = screenDone
		m.results = msg.results
		m.err = msg.err
		return m, nil
	}

	return m, nil
}

func (m model) updateSelect(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		m.quitting = true
		return m, tea.Quit

	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}

	case "down", "j":
		if m.cursor < len(m.components)-1 {
			m.cursor++
		}

	case " ":
		m.selected[m.cursor] = !m.selected[m.cursor]

	case "a":
		for i := range m.components {
			m.selected[i] = true
		}

	case "enter":
		selected := m.selectedComponents()
		if len(selected) == 0 {
			return m, nil
		}
		return m.startDownload(selected)
	}

	return m, nil
}

func (m model) startDownload(components []entity.Component) (model, tea.Cmd) {
	m.screen = screenDownload
	m.percent = make(map[string]float64, len(components))
	m.status = make(map[string]string, len(components))
	m.progress = make(map[string]progress.Model, len(components))

	for _, c := range components {
		p := progress.New(progress.WithDefaultGradient())
		p.Width = 40
		m.progress[c.ID] = p
		m.status[c.ID] = "starting..."
	}

	ch := make(chan tea.Msg, len(components)*8+1)
	m.downloadCh = ch

	ctx := m.ctx
	handler := m.application.Download

	go func() {
		reporter := func(id string, downloaded, total int64) {
			var pct float64
			status := fmt.Sprintf("%s / ?", formatBytes(downloaded))
			if total > 0 {
				pct = float64(downloaded) / float64(total)
				status = fmt.Sprintf("%s / %s", formatBytes(downloaded), formatBytes(total))
			}
			select {
			case ch <- progressMsg{componentID: id, percent: pct, status: status}:
			case <-ctx.Done():
			}
		}

		results, err := handler.Handle(ctx, download.Command{
			Components: components,
			Reporter:   reporter,
		})

		select {
		case ch <- downloadFinishedMsg{results: results, err: err}:
		case <-ctx.Done():
		}
	}()

	return m, waitDownloadMsg(ch)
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

func (m model) selectedComponents() []entity.Component {
	out := make([]entity.Component, 0)
	for i, c := range m.components {
		if m.selected[i] {
			comp := c
			comp.DownloadPath = m.outputPath
			out = append(out, comp)
		}
	}
	return out
}

func (m model) View() string {
	if m.quitting {
		return ""
	}

	var b strings.Builder

	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	subtitleStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	okStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196"))

	b.WriteString(titleStyle.Render("ReHLDS Downloader"))
	b.WriteString("\n")
	b.WriteString(subtitleStyle.Render("Select components to download (↑/↓ move, space toggle, a all, enter start, q quit)"))
	b.WriteString("\n\n")

	switch m.screen {
	case screenSelect:
		for i, c := range m.components {
			cursor := "  "
			if m.cursor == i {
				cursor = "> "
			}
			check := "[ ]"
			if m.selected[i] {
				check = "[x]"
			}
			line := fmt.Sprintf("%s%s %s — %s", cursor, check, c.Name, c.GitHubRepo)
			if m.cursor == i {
				line = lipgloss.NewStyle().Bold(true).Render(line)
			}
			b.WriteString(line)
			b.WriteString("\n")
		}
		b.WriteString("\n")
		b.WriteString(subtitleStyle.Render(fmt.Sprintf("Output: %s", m.outputPath)))

	case screenDownload:
		b.WriteString("Downloading...\n\n")
		for id, p := range m.progress {
			name := id
			for _, c := range m.components {
				if c.ID == id {
					name = c.Name
					break
				}
			}
			b.WriteString(fmt.Sprintf("%-14s %s\n", name, m.status[id]))
			b.WriteString(p.ViewAs(m.percent[id]))
			b.WriteString("\n\n")
		}

	case screenDone:
		if m.err != nil {
			b.WriteString(errStyle.Render(fmt.Sprintf("✗ Download failed: %v", m.err)))
			b.WriteString("\n\n")
		}
		for _, r := range m.results {
			if r.SavedPath != "" {
				b.WriteString(okStyle.Render(fmt.Sprintf("✓ %s %s → %s", r.Component.Name, r.Release.TagName, r.SavedPath)))
				b.WriteString("\n")
			}
		}
		b.WriteString("\n")
		b.WriteString(subtitleStyle.Render("Press q or enter to exit"))
	}

	return b.String()
}

type progressMsg struct {
	componentID string
	percent     float64
	status      string
}

type downloadFinishedMsg struct {
	results []download.Result
	err     error
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
