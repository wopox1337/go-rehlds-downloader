package done

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
	downloadcmd "github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
)

// Model is the final screen: a summary of every component download with its
// status and reason. Any key or mouse click exits.
type Model struct {
	results    []downloadcmd.Result
	err        error
	components []entity.Component
	duration   time.Duration

	viewport shared.Rect
	content  shared.Rect
}

func New(results []downloadcmd.Result, err error, components []entity.Component, duration time.Duration) Model {
	return Model{
		results:    results,
		err:        err,
		components: components,
		duration:   duration,
	}
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case shared.ViewportMsg:
		m.viewport = msg.Viewport
		m.content = msg.Content
	case tea.KeyMsg:
		slog.Debug("exiting from done screen")
		return m, shared.Quit()
	case tea.MouseEvent:
		if msg.Type == tea.MouseLeft && msg.Action == tea.MouseActionPress {
			slog.Debug("exiting from done screen")
			return m, shared.Quit()
		}
	}
	return m, nil
}

func (m Model) View() string {
	var b strings.Builder

	if total := totalDownloadedBytes(m.results); total > 0 {
		b.WriteString(lipgloss.NewStyle().Bold(true).Render(
			fmt.Sprintf("Downloaded %s in %s", shared.FormatBytes(total), shared.FormatDuration(m.duration)),
		))
		b.WriteString("\n\n")
	}

	b.WriteString(shared.ResultsTable(m.resultsRows()))
	b.WriteString("\n\n")

	b.WriteString(shared.MutedStyle.Render("Press any key to exit"))
	return b.String()
}

// resultsRows builds the done-screen rows, coloring the status cell green for
// OK and red for FAIL. A component with multiple archives renders one row per
// archive.
func (m Model) resultsRows() [][]string {
	byID := make(map[string]downloadcmd.Result, len(m.results))
	for _, r := range m.results {
		byID[r.Component.ID] = r
	}

	rows := make([][]string, 0, len(m.components))
	for _, c := range m.components {
		r, ok := byID[c.ID]
		if !ok || len(r.Archives) == 0 {
			rows = append(rows, []string{shared.FailStyle.Render("✗ FAIL"), c.Name, "-", "-"})
			continue
		}
		for _, ar := range r.Archives {
			label := c.Name
			if l := ar.Source.Label(); l != "" {
				label = c.Name + " (" + l + ")"
			}
			release := ar.Artifact.Version
			if release == "" {
				release = "-"
			}
			switch {
			case ar.Err != nil:
				rows = append(rows, []string{
					shared.FailStyle.Render("✗ FAIL"),
					label,
					release,
					ar.Err.Error(),
				})
			default:
				rows = append(rows, []string{
					shared.OkStyle.Render("✓ OK"),
					label,
					release,
					filepath.Base(ar.SavedPath),
				})
			}
		}
	}
	return rows
}

func totalDownloadedBytes(results []downloadcmd.Result) int64 {
	var total int64
	for _, r := range results {
		for _, ar := range r.Archives {
			if ar.Err == nil {
				total += ar.Artifact.Size
			}
		}
	}
	return total
}
