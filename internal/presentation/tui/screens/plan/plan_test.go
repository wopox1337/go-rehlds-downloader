package plan

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/presentation/tui/shared"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
)

func TestPlanPreviewRequiresAllArtifacts(t *testing.T) {
	m := New(context.Background(), nil, getplan.Query{TargetOS: entity.OSLinux, TargetGame: entity.Game{Name: "Day of Defeat"}})
	n, _ := m.Update(shared.ViewportMsg{Content: shared.Rect{Height: 22}})
	m = n.(Model)
	if !strings.Contains(m.View(), "Resolving") {
		t.Fatal(m.View())
	}
	key := tea.KeyMsg{Type: tea.KeyEnter}
	download := entity.DownloadPlan{Components: []entity.ComponentPlan{{
		Component: entity.Component{ID: "hlds", Name: "HLDS"}, Version: "steam_legacy",
		Artifacts: []entity.Artifact{{Name: "engine.tar.xz"}, {Name: "dod.tar.xz"}},
	}}}
	n, _ = m.Update(result{owner: new(struct{ identity byte }), plan: download})
	if n.(Model).result != nil {
		t.Fatal("stale asynchronous result accepted")
	}
	n, _ = m.Update(result{owner: m.owner, err: errors.New("checksum")})
	if _, cmd := n.Update(key); cmd != nil || !strings.Contains(n.View(), "checksum") {
		t.Fatal(n.View())
	}
	n, _ = m.Update(result{owner: m.owner, plan: download})
	if !strings.Contains(n.View(), "dod.tar.xz") {
		t.Fatal(n.View())
	}
	_, cmd := n.Update(key)
	if cmd == nil {
		t.Fatal("verified plan did not advance")
	}
	got := cmd().(shared.PlanConfirmedMsg)
	if got.Plan.Components[0].Artifacts[0].Name != "engine.tar.xz" {
		t.Fatal(got)
	}
	if _, cmd = n.Update(tea.KeyMsg{Type: tea.KeyEsc}); cmd == nil {
		t.Fatal("Esc should go back")
	}
}
