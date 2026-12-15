package plan

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
)

type result struct {
	owner *struct{ identity byte }
	plan  entity.DownloadPlan
	err   error
}

// Model previews the exact resolved artifacts in install order.
type Model struct {
	ctx            context.Context
	handler        *getplan.Handler
	query          getplan.Query
	owner          *struct{ identity byte }
	result         *result
	height, offset int
}

func New(ctx context.Context, handler *getplan.Handler, q getplan.Query) Model {
	return Model{ctx: ctx, handler: handler, query: q, owner: new(struct{ identity byte })}
}

func (m Model) Init() tea.Cmd {
	return func() tea.Msg {
		p, err := m.handler.Handle(m.ctx, m.query)
		return result{owner: m.owner, plan: p, err: err}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case shared.ViewportMsg:
		m.height = max(1, msg.Content.Height-5)
	case result:
		if msg.owner == m.owner {
			m.result = &msg
		}
	case tea.MouseMsg:
		if msg.Type == tea.MouseWheelUp {
			m.offset = max(0, m.offset-1)
		}
		if msg.Type == tea.MouseWheelDown {
			m.offset = min(max(0, len(m.rows())-max(1, m.height)), m.offset+1)
		}
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, shared.Keys.Quit):
			return m, shared.Quit()
		case key.Matches(msg, shared.Keys.Back):
			return m, func() tea.Msg { return shared.BackMsg{} }
		case key.Matches(msg, shared.Keys.Up):
			m.offset = max(0, m.offset-1)
		case key.Matches(msg, shared.Keys.Down):
			m.offset = min(max(0, len(m.rows())-max(1, m.height)), m.offset+1)
		case key.Matches(msg, shared.Keys.Start):
			if m.ready() {
				return m, func() tea.Msg { return shared.PlanConfirmedMsg{Plan: m.result.plan} }
			}
		}
	}
	return m, nil
}

func (m Model) ready() bool {
	if m.result == nil || m.result.err != nil || len(m.result.plan.Components) == 0 {
		return false
	}
	for _, c := range m.result.plan.Components {
		if c.Err != nil || len(c.Failures) > 0 || len(c.Artifacts) == 0 {
			return false
		}
	}
	return true
}

func (m Model) rows() []string {
	if m.result == nil {
		return []string{"Resolving releases and checksums…"}
	}
	if m.result.err != nil {
		return []string{m.result.err.Error()}
	}
	var rows []string
	for _, c := range m.result.plan.Components {
		rows = append(rows, c.Component.Name+" "+c.Version)
		if c.Err != nil {
			rows = append(rows, "  "+c.Err.Error())
		}
		for _, fail := range c.Failures {
			rows = append(rows, "  "+fail.Err.Error())
		}
		for _, a := range c.Artifacts {
			suffix := ""
			if a.LocalOnly {
				suffix = " (verified local cache required)"
			}
			rows = append(rows, fmt.Sprintf("  %s  (%.1f MiB)%s", a.Name, float64(a.Size)/(1024*1024), suffix))
		}
	}
	return rows
}

func (m Model) View() string {
	rows := m.rows()
	first := min(m.offset, len(rows))
	last := min(len(rows), first+max(1, m.height))
	help := "Esc: change selection  ↑/↓: scroll"
	if m.ready() {
		help = "Enter: install  " + help
	}
	return "Install plan · " + m.query.TargetGame.DisplayName() + " · " + string(m.query.TargetOS) + "\n\n" + strings.Join(rows[first:last], "\n") + "\n\n" + help
}
