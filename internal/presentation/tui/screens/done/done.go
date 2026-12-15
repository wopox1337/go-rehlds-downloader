package done

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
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
	scroll     shared.Scroll

	viewport shared.Rect
	content  shared.Rect
}

func New(results []downloadcmd.Result, err error, components []entity.Component, duration time.Duration) Model {
	return Model{
		results:    results,
		err:        err,
		components: components,
		duration:   duration,
		scroll:     shared.NewScroll(shared.UnboundedRows),
	}
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case shared.ViewportMsg:
		m.viewport = msg.Viewport
		m.content = msg.Content
		m = m.refit()
	case tea.MouseMsg:
		return m.updateMouse(msg)
	case tea.KeyMsg:
		if key.Matches(msg, shared.Keys.Up) {
			m.scroll = m.scroll.MoveUp()
			return m, nil
		}
		if key.Matches(msg, shared.Keys.Down) {
			m.scroll = m.scroll.MoveDown(len(m.resultsRows()))
			return m, nil
		}
		slog.Debug("exiting from done screen")
		return m, shared.Quit()
	}
	return m, nil
}

func (m Model) View() string {
	var b strings.Builder

	if summary := m.summaryView(); summary != "" {
		b.WriteString(summary)
		b.WriteString("\n\n")
	}

	rows := m.resultsRows()
	m = m.refit()
	b.WriteString(shared.ResultsTable(m.scroll.WindowRows(rows)))
	if hint := m.scroll.Hint(len(rows)); hint != "" {
		b.WriteString(hint)
		b.WriteString("\n")
	}
	b.WriteString("\n")

	b.WriteString(shared.MutedStyle.Render("Press any key to exit"))
	return b.String()
}

// summaryView is the "Downloaded X in Y" header, empty when nothing was saved.
func (m Model) summaryView() string {
	if total := totalDownloadedBytes(m.results); total > 0 {
		return lipgloss.NewStyle().Bold(true).Render(
			fmt.Sprintf("Downloaded %s in %s", shared.FormatBytes(total), shared.FormatDuration(m.duration)),
		)
	}
	return ""
}

// refit sizes the scroll window against the enforced content height using the
// results rows' wrapping-aware heights plus the surrounding chrome, so the
// screen fits and the scroll hint stays visible instead of being clipped.
func (m Model) refit() Model {
	if m.content.Height > 0 {
		rows := m.resultsRows()
		m.scroll = m.scroll.FitHeights(
			shared.ResultsRowHeights(rows),
			m.content.Height,
			m.outsideRows(),
		)
	}
	return m
}

// outsideRows counts the terminal rows the results table and scroll hint share
// with the surrounding chrome: the optional summary header, the table header,
// the blank after the table and the exit line. (These chrome pieces are
// single-line, so a fixed count is exact.)
func (m Model) outsideRows() int {
	n := shared.TableHeaderRows + 1 + 1 // table header + blank after the table + exit line
	if m.summaryView() != "" {
		n += 2 // summary line + blank after it
	}
	return n
}

// updateMouse routes mouse events: the wheel scrolls the results list, a left
// click exits.
func (m Model) updateMouse(msg tea.MouseMsg) (Model, tea.Cmd) {
	switch msg.Type {
	case tea.MouseWheelUp:
		m.scroll = m.scroll.MoveUp()
	case tea.MouseWheelDown:
		m.scroll = m.scroll.MoveDown(len(m.resultsRows()))
	case tea.MouseLeft:
		if msg.Action == tea.MouseActionPress {
			slog.Debug("exiting from done screen")
			return m, shared.Quit()
		}
	}
	return m, nil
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
			rows = append(rows, []string{shared.FailStyle.Render("[FAIL]"), c.Name, "-", "-"})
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
					shared.FailStyle.Render("[FAIL]"),
					label,
					release,
					ar.Err.Error(),
				})
			default:
				status := "[OK]"
				if ar.Reused {
					status = "[CACHE]"
				}
				rows = append(rows, []string{
					shared.OkStyle.Render(status),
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
