package cli

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/resolve"
)

func TestEngineChoicesShareDependencyResolver(t *testing.T) {
	a, err := app.New(app.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	dod := target(entity.OSLinux, entity.Game{ID: "dod"})
	if req, err := withEngine(ctx, a, "hlds-legacy", dod, nil); err != nil || len(req) != 1 || req[0].Version != "steam_legacy" {
		t.Fatalf("DoD should keep its own GameDLL: req=%v err=%v", req, err)
	}
	for _, tc := range []struct {
		engine    string
		target    entity.Target
		component string
	}{
		{"hlds-legacy", dod, "regamedll"},
		{"hlds-public", dod, "regamedll_bots"},
		{"rehlds", dod, ""},
		{"hlds-public", target(entity.OSLinux, entity.Game{ID: "cstrike"}), "rehlds"},
		{"hlds-legacy", target(entity.OSLinux, entity.Game{ID: "cstrike"}), "rehlds"},
	} {
		var addons []entity.VersionRequirement
		if tc.component != "" {
			addons = append(addons, entity.VersionRequirement{ID: tc.component})
		}
		_, err := withEngine(ctx, a, tc.engine, tc.target, addons)
		if !errors.Is(err, entity.ErrIncompatibleTarget) {
			t.Fatalf("%v: got %v", tc, err)
		}
	}
	reqs, err := withEngine(ctx, a, "rehlds", target(entity.OSWin32, entity.Game{ID: "cstrike"}), []entity.VersionRequirement{{ID: "rehlds", Version: "3.15.0.896"}})
	if err != nil || len(reqs) != 2 || reqs[0].Version != "steam_legacy" || reqs[1].Version != "3.15.0.896" {
		t.Fatalf("got %v, %v", reqs, err)
	}
	_, err = withEngine(ctx, a, "hlds-public", target(entity.OSLinux, entity.Game{ID: "valve"}), []entity.VersionRequirement{{ID: "hlds"}})
	if err == nil || !strings.Contains(err.Error(), "either --engine") {
		t.Fatalf("duplicate engine got %v", err)
	}
}

func TestBotsResolveTheirGameDLL(t *testing.T) {
	a, err := app.New(app.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cs := target(entity.OSLinux, entity.Game{ID: "cstrike"})
	addons := []entity.VersionRequirement{{ID: "regamedll_bots"}}
	for _, engine := range []string{"hlds-public", "hlds-legacy"} {
		if _, err := withEngine(ctx, a, engine, cs, addons); !errors.Is(err, entity.ErrIncompatibleTarget) {
			t.Fatalf("%s: %v", engine, err)
		}
	}
	reqs, err := withEngine(ctx, a, "rehlds", cs, addons)
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.Resolve.Handle(ctx, resolve.Query{Requirements: reqs, Target: cs})
	if err != nil {
		t.Fatal(err)
	}
	first, second := slices.Index(r.Order, "regamedll"), slices.Index(r.Order, "regamedll_bots")
	if first < 0 || second < 0 || first >= second {
		t.Fatalf("expected GameDLL before bots: %v", r.Order)
	}
	if len(r.Components["regamedll_bots"].Dependencies) != 1 || r.Components["regamedll_bots"].Dependencies[0].ID != "regamedll" {
		t.Fatalf("%+v", r.Components)
	}
}
