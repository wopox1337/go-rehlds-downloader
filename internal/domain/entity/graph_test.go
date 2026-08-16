package entity

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func testComponent(id string, versions ...ComponentVersion) Component {
	return Component{ID: id, Versions: versions}
}

func mustGraph(t *testing.T, components []Component) *DependencyGraph {
	t.Helper()
	g, err := NewDependencyGraph(components)
	if err != nil {
		t.Fatalf("NewDependencyGraph: %v", err)
	}
	return g
}

func TestNewDependencyGraphNodesAndEdges(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("rehlds", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{
			{ID: "metamod_r"},
			{ID: "reapi", Optional: true},
		}}),
		testComponent("metamod_r"),
		testComponent("reapi"),
	})

	if got, want := g.Nodes(), []string{"rehlds", "metamod_r", "reapi"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Nodes() = %v, want %v", got, want)
	}

	deps := g.Dependencies("rehlds")
	wantDeps := []ComponentDependency{
		{ID: "metamod_r"},
		{ID: "reapi", Optional: true},
	}
	if !reflect.DeepEqual(deps, wantDeps) {
		t.Errorf("Dependencies(rehlds) = %v, want %v", deps, wantDeps)
	}
	if deps := g.Dependencies("reapi"); len(deps) != 0 {
		t.Errorf("Dependencies(reapi) = %v, want none", deps)
	}
	if deps := g.Dependencies("unknown"); deps != nil {
		t.Errorf("Dependencies(unknown) = %v, want nil", deps)
	}
}

func TestNewDependencyGraphDedupesEdges(t *testing.T) {
	dup := ComponentDependency{ID: "metamod_r"}
	g := mustGraph(t, []Component{
		testComponent("a", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{dup}},
			ComponentVersion{Version: "2.0.0", Dependencies: []ComponentDependency{dup, {ID: "b"}}}),
		testComponent("metamod_r"),
		testComponent("b"),
	})

	deps := g.Dependencies("a")
	want := []ComponentDependency{{ID: "metamod_r"}, {ID: "b"}}
	if !reflect.DeepEqual(deps, want) {
		t.Errorf("Dependencies(a) = %v, want deduplicated %v", deps, want)
	}
}

func TestNewDependencyGraphPreservesQualifiedIDs(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("csdm:regamedll", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{
			{ID: "csdm:metamod_r", Constraint: "^2.0.0"},
			{ID: "rehlds"},
			{ID: "other:unknown", Optional: true},
		}}),
		testComponent("csdm:metamod_r"),
		testComponent("rehlds"),
	})

	if got := g.Nodes(); !reflect.DeepEqual(got, []string{"csdm:regamedll", "csdm:metamod_r", "rehlds"}) {
		t.Errorf("Nodes() = %v, want catalog-qualified ids preserved", got)
	}

	deps := g.Dependencies("csdm:regamedll")
	want := []ComponentDependency{
		{ID: "csdm:metamod_r", Constraint: "^2.0.0"},
		{ID: "rehlds"},
		{ID: "other:unknown", Optional: true},
	}
	if !reflect.DeepEqual(deps, want) {
		t.Errorf("Dependencies(csdm:regamedll) = %v, want %v", deps, want)
	}
}

func TestNewDependencyGraphRejectsEmptyID(t *testing.T) {
	_, err := NewDependencyGraph([]Component{testComponent("  ")})
	if err == nil || !strings.Contains(err.Error(), "without an id") {
		t.Fatalf("err = %v, want an empty id error", err)
	}
}

func TestNewDependencyGraphRejectsDuplicateQualifiedIDs(t *testing.T) {
	_, err := NewDependencyGraph([]Component{
		testComponent("mod", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "x"}}}),
		testComponent("mod"),
	})
	if !errors.Is(err, ErrDuplicateComponentID) {
		t.Fatalf("err = %v, want ErrDuplicateComponentID", err)
	}

	// Qualified-id collision: a secondary component qualified as "csdm:mod"
	// collides with a component already carrying that qualified id.
	_, err = NewDependencyGraph([]Component{
		{ID: "mod", CatalogID: "csdm"},
		{ID: "csdm:mod"},
	})
	if !errors.Is(err, ErrDuplicateComponentID) {
		t.Fatalf("qualified collision err = %v, want ErrDuplicateComponentID", err)
	}
}

func TestTransitiveDependenciesChain(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("app", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "reapi"}}}),
		testComponent("reapi", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "metamod_r"}}}),
		testComponent("metamod_r", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "rehlds"}}}),
		testComponent("rehlds"),
	})

	got := g.TransitiveDependencies("app")
	want := []string{"reapi", "metamod_r", "rehlds"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TransitiveDependencies(app) = %v, want %v", got, want)
	}
	if got := g.TransitiveDependencies("rehlds"); got != nil {
		t.Errorf("TransitiveDependencies(rehlds) = %v, want nil", got)
	}
	if got := g.TransitiveDependencies("unknown"); got != nil {
		t.Errorf("TransitiveDependencies(unknown) = %v, want nil", got)
	}
}

func TestTransitiveDependenciesDiamondIsDeterministic(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("root", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{
			{ID: "a"}, {ID: "b"},
		}}),
		testComponent("a", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "shared"}}}),
		testComponent("b", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "shared"}}}),
		testComponent("shared"),
	})

	got := g.TransitiveDependencies("root")
	want := []string{"a", "shared", "b"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TransitiveDependencies(root) = %v, want %v (deduplicated pre-order)", got, want)
	}
}

func TestTransitiveDependenciesIncludesSelfThroughCycle(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("a", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "b"}}}),
		testComponent("b", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "a"}}}),
	})

	got := g.TransitiveDependencies("a")
	want := []string{"b", "a"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TransitiveDependencies(a) = %v, want %v (self reachable through the cycle)", got, want)
	}
}

func TestTransitiveDependenciesIncludesUnknownTargets(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("app", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "undeclared"}}}),
		testComponent("base"),
	})

	got := g.TransitiveDependencies("app")
	if !reflect.DeepEqual(got, []string{"undeclared"}) {
		t.Errorf("TransitiveDependencies(app) = %v, want the undeclared leaf preserved", got)
	}
}

func TestTopologicalOrder(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("root", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "a"}, {ID: "b"}}}),
		testComponent("a", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "leaf"}}}),
		testComponent("b", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "leaf"}}}),
		testComponent("leaf"),
		testComponent("standalone"),
	})

	got, err := g.TopologicalOrder()
	if err != nil {
		t.Fatalf("TopologicalOrder: %v", err)
	}
	want := []string{"leaf", "b", "a", "standalone", "root"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TopologicalOrder() = %v, want %v (dependencies before dependents)", got, want)
	}
}

func TestTopologicalOrderEmptyGraph(t *testing.T) {
	g := mustGraph(t, nil)
	got, err := g.TopologicalOrder()
	if err != nil || len(got) != 0 {
		t.Fatalf("TopologicalOrder(empty) = %v, %v; want empty, nil", got, err)
	}
}

func TestTopologicalOrderRejectsCycleWithPath(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("metamod_r", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "rehlds"}}}),
		testComponent("rehlds", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "metamod_r"}}}),
	})

	_, err := g.TopologicalOrder()
	if !errors.Is(err, ErrDependencyCycle) {
		t.Fatalf("err = %v, want ErrDependencyCycle", err)
	}
	if !strings.Contains(err.Error(), "metamod_r -> rehlds -> metamod_r") {
		t.Errorf("err = %q, want the cycle path for useful context", err)
	}
}

func TestTopologicalOrderRejectsSelfDependency(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("a", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "a"}}}),
	})
	_, err := g.TopologicalOrder()
	if !errors.Is(err, ErrDependencyCycle) {
		t.Fatalf("err = %v, want ErrDependencyCycle for a self-dependency", err)
	}
}

func TestCyclesNone(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("root", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "leaf"}}}),
		testComponent("leaf"),
	})
	if cycles := g.Cycles(); len(cycles) != 0 {
		t.Errorf("Cycles() = %v, want none", cycles)
	}
}

func TestCyclesTwoNode(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("a", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "b"}}}),
		testComponent("b", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "a"}}}),
	})

	cycles := g.Cycles()
	want := [][]string{{"a", "b", "a"}}
	if !reflect.DeepEqual(cycles, want) {
		t.Errorf("Cycles() = %v, want %v", cycles, want)
	}
}

func TestCyclesSelfDependency(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("a", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "a"}}}),
	})

	cycles := g.Cycles()
	want := [][]string{{"a", "a"}}
	if !reflect.DeepEqual(cycles, want) {
		t.Errorf("Cycles() = %v, want %v", cycles, want)
	}
}

func TestCyclesNestedReportedOnce(t *testing.T) {
	g := mustGraph(t, []Component{
		testComponent("a", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "b"}}}),
		testComponent("b", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "c"}, {ID: "a"}}}),
		testComponent("c", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "a"}}}),
	})

	cycles := g.Cycles()
	want := [][]string{{"a", "b", "c", "a"}, {"a", "b", "a"}}
	if !reflect.DeepEqual(cycles, want) {
		t.Errorf("Cycles() = %v, want %v", cycles, want)
	}
}

func TestCyclesDeterministic(t *testing.T) {
	components := []Component{
		testComponent("x", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "y"}}}),
		testComponent("y", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "z"}, {ID: "x"}}}),
		testComponent("z", ComponentVersion{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "y"}}}),
	}

	want := [][]string{{"x", "y", "x"}, {"y", "z", "y"}}
	for i := 0; i < 5; i++ {
		got := mustGraph(t, components).Cycles()
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Cycles() run %d = %v, want %v", i, got, want)
		}
	}
}
