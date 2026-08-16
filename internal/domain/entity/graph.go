package entity

import (
	"fmt"
	"strings"
)

// DependencyGraph is a deterministic directed graph of component dependencies.
// Nodes are components identified by their effective (possibly
// catalog-qualified) ids; edges are the dependency requirements declared by
// the components' versions. The graph is pure structural data: component ids
// and constraint references are opaque strings preserved verbatim, so it
// neither selects versions nor evaluates constraints — that is the job of the
// resolver. All traversal methods are deterministic: nodes follow insertion
// order and edges follow declaration order.
type DependencyGraph struct {
	nodes []string
	edges map[string][]ComponentDependency
}

// NewDependencyGraph builds a component-level dependency graph from the given
// components. Nodes are the components' effective ids (Component.QualifiedID)
// in the given order. Every declared dependency of every declared version adds
// an edge, deduplicated by (target id, constraint, optional) keeping the first
// declaration; yanked versions are not special-cased — the graph stays a
// faithful structural model and resolution policy is left to the resolver.
//
// Dependency target ids are preserved verbatim: an already-qualified id stays
// qualified and a bare id stays bare. Whether a target resolves to a component
// of the catalog is the resolver's concern, not the graph's.
//
// It returns an error for components without an id or for duplicate effective
// ids.
func NewDependencyGraph(components []Component) (*DependencyGraph, error) {
	g := &DependencyGraph{edges: make(map[string][]ComponentDependency, len(components))}
	seen := make(map[string]bool, len(components))
	for _, c := range components {
		id := c.QualifiedID()
		if strings.TrimSpace(id) == "" {
			return nil, fmt.Errorf("dependency graph: component without an id")
		}
		if seen[id] {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateComponentID, id)
		}
		seen[id] = true
		g.nodes = append(g.nodes, id)
	}

	for _, c := range components {
		from := c.QualifiedID()
		for _, v := range c.Versions {
			for _, dep := range v.Dependencies {
				if g.hasEdge(from, dep) {
					continue
				}
				g.edges[from] = append(g.edges[from], ComponentDependency{
					ID:         dep.ID,
					Constraint: dep.Constraint,
					Optional:   dep.Optional,
				})
			}
		}
	}
	return g, nil
}

// Nodes returns the component ids in insertion order.
func (g *DependencyGraph) Nodes() []string {
	out := make([]string, len(g.nodes))
	copy(out, g.nodes)
	return out
}

// Has reports whether id is a node of the graph.
func (g *DependencyGraph) Has(id string) bool {
	for _, n := range g.nodes {
		if n == id {
			return true
		}
	}
	return false
}

// Dependencies returns the direct dependency requirements of id in declaration
// order (nil when id is unknown or declares no dependencies). Edge order
// reflects first declaration across all versions.
func (g *DependencyGraph) Dependencies(id string) []ComponentDependency {
	return append([]ComponentDependency(nil), g.edges[id]...)
}

// TransitiveDependencies returns the component ids reachable from id through
// its dependencies in deterministic pre-order (a dependency appears before its
// own dependencies) without duplicates. Targets that are not nodes of the
// graph are included as leaves — the graph cannot judge them. id itself is
// not included unless it is reachable from itself through a cycle.
func (g *DependencyGraph) TransitiveDependencies(id string) []string {
	if len(g.edges[id]) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(g.nodes))
	var out []string
	var visit func(u string)
	visit = func(u string) {
		for _, dep := range g.edges[u] {
			w := dep.ID
			if seen[w] {
				continue
			}
			seen[w] = true
			out = append(out, w)
			visit(w)
		}
	}
	visit(id)
	return out
}

// TopologicalOrder returns the component ids in an install-friendly order
// where every dependency precedes its dependent (reverse Kahn's algorithm;
// node insertion order breaks ties, so the result is deterministic). It fails
// with ErrDependencyCycle when the graph contains a cycle, wrapping the cycle
// path so callers get useful context. Edges toward ids that are not nodes of
// the graph are ignored, since only declared components can be ordered.
func (g *DependencyGraph) TopologicalOrder() ([]string, error) {
	if cycles := g.Cycles(); len(cycles) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrDependencyCycle, describeCycles(cycles))
	}

	indegree := make(map[string]int, len(g.nodes))
	for _, id := range g.nodes {
		indegree[id] = 0
	}
	for _, deps := range g.edges {
		for _, dep := range deps {
			if _, ok := indegree[dep.ID]; ok {
				indegree[dep.ID]++
			}
		}
	}

	queue := make([]string, 0, len(g.nodes))
	for _, id := range g.nodes {
		if indegree[id] == 0 {
			queue = append(queue, id)
		}
	}

	out := make([]string, 0, len(g.nodes))
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		out = append(out, u)
		for _, dep := range g.edges[u] {
			if _, ok := indegree[dep.ID]; ok {
				indegree[dep.ID]--
				if indegree[dep.ID] == 0 {
					queue = append(queue, dep.ID)
				}
			}
		}
	}

	// Kahn emits dependents before dependencies; reverse for install order.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// Cycles returns the elementary dependency cycles of the graph, each as the
// id path from its entry point back to it (["a","b","a"] for a→b→a). Self
// dependencies surface as ["a","a"]. The result is deterministic: every
// elementary cycle is reported exactly once, ordered by its smallest node
// index and traversed in edge declaration order.
func (g *DependencyGraph) Cycles() [][]string {
	index := make(map[string]int, len(g.nodes))
	for i, id := range g.nodes {
		index[id] = i
	}

	var cycles [][]string
	inStack := make(map[string]bool, len(g.nodes))
	stack := make([]string, 0, len(g.nodes))

	// For every start node s (in insertion order), enumerate the cycles whose
	// smallest-index node is s. Restricting traversal to nodes with index >=
	// index[s] guarantees every elementary cycle is found exactly once.
	for _, s := range g.nodes {
		stack = append(stack, s)
		inStack[s] = true
		var dfs func(u string)
		dfs = func(u string) {
			for _, dep := range g.edges[u] {
				w := dep.ID
				if index[w] < index[s] {
					continue
				}
				if w == s {
					cycle := make([]string, 0, len(stack)+1)
					cycle = append(cycle, stack...)
					cycle = append(cycle, s)
					cycles = append(cycles, cycle)
					continue
				}
				if inStack[w] {
					continue
				}
				stack = append(stack, w)
				inStack[w] = true
				dfs(w)
				delete(inStack, w)
				stack = stack[:len(stack)-1]
			}
		}
		dfs(s)
		delete(inStack, s)
		stack = stack[:0]
	}
	return cycles
}

func (g *DependencyGraph) hasEdge(from string, want ComponentDependency) bool {
	for _, dep := range g.edges[from] {
		if dep.ID == want.ID && dep.Constraint == want.Constraint && dep.Optional == want.Optional {
			return true
		}
	}
	return false
}

func describeCycles(cycles [][]string) string {
	parts := make([]string, 0, len(cycles))
	for _, cycle := range cycles {
		parts = append(parts, strings.Join(cycle, " -> "))
	}
	return strings.Join(parts, "; ")
}
