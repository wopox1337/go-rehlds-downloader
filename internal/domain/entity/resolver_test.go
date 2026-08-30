package entity

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// dep is a shorthand for a required dependency.
func dep(id string, constraints ...string) ComponentDependency {
	c := ComponentDependency{ID: id}
	if len(constraints) > 0 {
		c.Constraint = constraints[0]
	}
	return c
}

// ver builds a component with a single declared version.
func ver(id, v string, deps ...ComponentDependency) Component {
	return Component{ID: id, Versions: ComponentVersions{{Version: v, Dependencies: deps}}}
}

// multi builds a component with several declared versions.
func multi(id string, versions ...ComponentVersion) Component {
	return Component{ID: id, Versions: versions}
}

func mustResolver(t *testing.T, components []Component) *Resolver {
	t.Helper()
	r, err := NewResolver(components)
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}
	return r
}

func mustResolve(t *testing.T, r *Resolver, req ResolutionRequest) Resolution {
	t.Helper()
	res, err := r.Resolve(req)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return res
}

func resolveErr(t *testing.T, r *Resolver, req ResolutionRequest) error {
	t.Helper()
	_, err := r.Resolve(req)
	if err == nil {
		t.Fatal("Resolve: expected an error, got none")
	}
	return err
}

func TestNewResolverRejectsDuplicateIDs(t *testing.T) {
	_, err := NewResolver([]Component{
		{ID: "mod", CatalogID: "csdm"},
		{ID: "csdm:mod"},
	})
	if !errors.Is(err, ErrDuplicateComponentID) {
		t.Fatalf("err = %v, want ErrDuplicateComponentID", err)
	}
}

func TestNewResolverRejectsEmptyID(t *testing.T) {
	_, err := NewResolver([]Component{testComponent("  ")})
	if err == nil || !strings.Contains(err.Error(), "without an id") {
		t.Fatalf("err = %v, want an empty id error", err)
	}
}

func TestResolveRejectsEmptyRequest(t *testing.T) {
	r := mustResolver(t, []Component{testComponent("a")})
	err := resolveErr(t, r, ResolutionRequest{})
	if !errors.Is(err, ErrNoComponents) {
		t.Fatalf("err = %v, want ErrNoComponents", err)
	}
}

func TestResolveRejectsUnknownComponent(t *testing.T) {
	r := mustResolver(t, []Component{testComponent("a")})
	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "ghost"}}})
	if !errors.Is(err, ErrUnknownComponent) {
		t.Fatalf("err = %v, want ErrUnknownComponent", err)
	}
}

func TestResolveRejectsDuplicateRequest(t *testing.T) {
	r := mustResolver(t, []Component{testComponent("a")})
	_, err := r.Resolve(ResolutionRequest{Requirements: []VersionRequirement{
		{ID: "a"}, {ID: "a"},
	}})
	if err == nil || !strings.Contains(err.Error(), "more than once") {
		t.Fatalf("err = %v, want a duplicate-request error", err)
	}
}

func TestResolveLatestOnlyComponent(t *testing.T) {
	r := mustResolver(t, []Component{testComponent("rehlds")})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "rehlds"}}})

	if got := res.Order; !reflect.DeepEqual(got, []string{"rehlds"}) {
		t.Errorf("Order = %v, want [rehlds]", got)
	}
	rc := res.Components["rehlds"]
	if rc.Version != "" {
		t.Errorf("Version = %q, want the implicit latest (empty)", rc.Version)
	}
	if rc.Pinned {
		t.Errorf("Pinned = true, want false for an unpinned request")
	}
}

func TestResolveSelectsHighestSemver(t *testing.T) {
	r := mustResolver(t, []Component{
		multi("reapi",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.5.0"},
			ComponentVersion{Version: "2.4.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "reapi"}}})
	if got := res.Components["reapi"].Version; got != "2.5.0" {
		t.Errorf("Version = %q, want 2.5.0 (highest semver)", got)
	}
}

func TestResolveRanksUnparseableVersionsByDeclaration(t *testing.T) {
	// "3.8.1.0" has four numeric segments and does not parse as SemVer; both
	// declared versions are unparseable so the first declared one wins
	// (catalogs list versions in descending order).
	r := mustResolver(t, []Component{
		multi("rehlds",
			ComponentVersion{Version: "4.x"},
			ComponentVersion{Version: "3.8.1.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "rehlds"}}})
	if got := res.Components["rehlds"].Version; got != "4.x" {
		t.Errorf("Version = %q, want 4.x (first declared)", got)
	}
}

func TestResolveRanksParseableAboveUnparseable(t *testing.T) {
	r := mustResolver(t, []Component{
		multi("comp",
			ComponentVersion{Version: "3.8.1.0"},
			ComponentVersion{Version: "1.2.3"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "comp"}}})
	if got := res.Components["comp"].Version; got != "1.2.3" {
		t.Errorf("Version = %q, want 1.2.3 (parseable ranks above unparseable)", got)
	}
}

func TestResolveSkipsYankedVersions(t *testing.T) {
	r := mustResolver(t, []Component{
		{ID: "comp", Versions: ComponentVersions{
			{Version: "1.0.0"},
			{Version: "2.0.0", Yanked: true, YankedReason: "broken"},
			{Version: "3.0.0", Yanked: true},
		}},
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "comp"}}})
	if got := res.Components["comp"].Version; got != "1.0.0" {
		t.Errorf("Version = %q, want 1.0.0 (yanked versions excluded)", got)
	}
}

func TestResolveFailsWhenEveryVersionIsYanked(t *testing.T) {
	r := mustResolver(t, []Component{
		{ID: "comp", Versions: ComponentVersions{
			{Version: "2.0.0", Yanked: true},
			{Version: "3.0.0", Yanked: true},
		}},
	})
	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "comp"}}})
	if !errors.Is(err, ErrUnsatisfiable) {
		t.Fatalf("err = %v, want ErrUnsatisfiable", err)
	}
}

func TestResolveTransitiveDependencies(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("app", "1.0.0", dep("reapi")),
		ver("reapi", "1.0.0", dep("metamod_r")),
		ver("metamod_r", "1.0.0", dep("rehlds")),
		ver("rehlds", "1.0.0"),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "app"}}})

	want := map[string]ResolvedComponent{
		"app":       {ID: "app", Version: "1.0.0", Dependencies: []ResolvedDependency{{ID: "reapi", Version: "1.0.0"}}},
		"reapi":     {ID: "reapi", Version: "1.0.0", Dependencies: []ResolvedDependency{{ID: "metamod_r", Version: "1.0.0"}}},
		"metamod_r": {ID: "metamod_r", Version: "1.0.0", Dependencies: []ResolvedDependency{{ID: "rehlds", Version: "1.0.0"}}},
		"rehlds":    {ID: "rehlds", Version: "1.0.0"},
	}
	if !reflect.DeepEqual(res.Components, want) {
		t.Errorf("Components = %+v, want %+v", res.Components, want)
	}
	if got, wantOrder := res.Order, []string{"rehlds", "metamod_r", "reapi", "app"}; !reflect.DeepEqual(got, wantOrder) {
		t.Errorf("Order = %v, want %v (dependencies first)", got, wantOrder)
	}
}

func TestResolveMergesDiamondConstraints(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", dep("a"), dep("b")),
		ver("a", "1.0.0", ComponentDependency{ID: "shared", Constraint: ">=2.0.0"}),
		ver("b", "1.0.0", ComponentDependency{ID: "shared", Constraint: "<3.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
			ComponentVersion{Version: "2.5.0"},
			ComponentVersion{Version: "3.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	if got := res.Components["shared"].Version; got != "2.5.0" {
		t.Errorf("shared Version = %q, want 2.5.0 (>=2.0.0 AND <3.0.0 merged)", got)
	}
	if got, wantOrder := res.Order, []string{"shared", "b", "a", "root"}; !reflect.DeepEqual(got, wantOrder) {
		t.Errorf("Order = %v, want %v", got, wantOrder)
	}
}

func TestResolveMergesDuplicateConstraints(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", ComponentDependency{ID: "shared", Constraint: ">=2.0.0"}),
		ver("a", "1.0.0", ComponentDependency{ID: "shared", Constraint: ">=2.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})
	if got := res.Components["shared"].Version; got != "2.0.0" {
		t.Errorf("shared Version = %q, want 2.0.0 (duplicate constraints deduplicated)", got)
	}
}

func TestResolveFailsOnConflictingConstraints(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", ComponentDependency{ID: "shared", Constraint: ">=2.0.0"}, ComponentDependency{ID: "shared", Constraint: "<2.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
		),
	})
	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})
	if !errors.Is(err, ErrUnsatisfiable) {
		t.Fatalf("err = %v, want ErrUnsatisfiable", err)
	}
}

func TestResolveRespectsPinnedVersion(t *testing.T) {
	r := mustResolver(t, []Component{
		multi("comp",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
			ComponentVersion{Version: "3.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "comp", Version: "1.0.0"}}})
	rc := res.Components["comp"]
	if rc.Version != "1.0.0" {
		t.Errorf("Version = %q, want 1.0.0 (pin never silently overridden)", rc.Version)
	}
	if !rc.Pinned {
		t.Errorf("Pinned = false, want true")
	}
}

func TestResolvePinnedVersionMustBeDeclared(t *testing.T) {
	r := mustResolver(t, []Component{
		multi("comp",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
		),
	})
	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "comp", Version: "9.9.9"}}})
	if !errors.Is(err, ErrVersionNotFound) {
		t.Fatalf("err = %v, want ErrVersionNotFound", err)
	}
}

func TestResolvePinnedVersionMustNotBeYanked(t *testing.T) {
	r := mustResolver(t, []Component{
		{ID: "comp", Versions: ComponentVersions{
			{Version: "1.0.0"},
			{Version: "2.0.0", Yanked: true},
		}},
	})
	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "comp", Version: "2.0.0"}}})
	if !errors.Is(err, ErrVersionYanked) {
		t.Fatalf("err = %v, want ErrVersionYanked", err)
	}
}

func TestResolvePinnedVersionConflictsWithConstraints(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", ComponentDependency{ID: "comp", Constraint: ">=2.0.0"}),
		multi("comp",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
		),
	})
	_, err := r.Resolve(ResolutionRequest{Requirements: []VersionRequirement{
		{ID: "root"},
		{ID: "comp", Version: "1.0.0"},
	}})
	if !errors.Is(err, ErrUnsatisfiable) {
		t.Fatalf("err = %v, want ErrUnsatisfiable for a pin conflicting with the merged constraints", err)
	}
}

func TestResolvePinOnLatestOnlyComponentFails(t *testing.T) {
	r := mustResolver(t, []Component{testComponent("rehlds")})
	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "rehlds", Version: "3.8.0"}}})
	if !errors.Is(err, ErrVersionNotFound) {
		t.Fatalf("err = %v, want ErrVersionNotFound", err)
	}
}

func TestResolveLatestOnlyComponentSatisfiesAnyConstraint(t *testing.T) {
	// A constraint on a component without declared versions cannot be
	// evaluated and is assumed satisfied; the component keeps its implicit
	// latest version.
	r := mustResolver(t, []Component{
		ver("app", "1.0.0", ComponentDependency{ID: "rehlds", Constraint: "^3.0.0"}),
		testComponent("rehlds"),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "app"}}})
	if got := res.Components["rehlds"].Version; got != "" {
		t.Errorf("rehlds Version = %q, want the implicit latest (empty)", got)
	}
}

func TestResolveRequiredUnknownDependencyFails(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("app", "1.0.0", dep("ghost")),
	})
	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "app"}}})
	if !errors.Is(err, ErrUnknownComponent) {
		t.Fatalf("err = %v, want ErrUnknownComponent", err)
	}
}

func TestResolveOptionalDependencyIncludedWhenResolvable(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", ComponentDependency{ID: "plugin", Optional: true}),
		ver("plugin", "1.0.0"),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	if got := res.Components["plugin"].Version; got != "1.0.0" {
		t.Errorf("plugin Version = %q, want 1.0.0 (optional included)", got)
	}
	if got, wantOrder := res.Order, []string{"plugin", "root"}; !reflect.DeepEqual(got, wantOrder) {
		t.Errorf("Order = %v, want %v", got, wantOrder)
	}
	root := res.Components["root"]
	wantDeps := []ResolvedDependency{{ID: "plugin", Version: "1.0.0", Optional: true}}
	if !reflect.DeepEqual(root.Dependencies, wantDeps) {
		t.Errorf("root.Dependencies = %+v, want %+v", root.Dependencies, wantDeps)
	}
}

func TestResolveOptionalDependencyDroppedWhenUnknown(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", ComponentDependency{ID: "ghost", Optional: true}),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})
	if _, ok := res.Components["ghost"]; ok {
		t.Errorf("ghost should be dropped from the resolution")
	}
	if got := res.Order; !reflect.DeepEqual(got, []string{"root"}) {
		t.Errorf("Order = %v, want [root]", got)
	}
}

func TestResolveOptionalDependencyDroppedWhenUnsatisfiable(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", ComponentDependency{ID: "plugin", Optional: true}),
		ver("plugin", "1.0.0", ComponentDependency{ID: "shared", Constraint: ">2.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})
	if _, ok := res.Components["plugin"]; ok {
		t.Errorf("plugin should be dropped when its subtree cannot resolve")
	}
}

func TestResolveOptionalDependencyDroppedWhenSubtreeUnknown(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", ComponentDependency{ID: "plugin", Optional: true}),
		ver("plugin", "1.0.0", dep("ghost")),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})
	if _, ok := res.Components["plugin"]; ok {
		t.Errorf("plugin should be dropped when a required dependency of its subtree is unknown")
	}
}

func TestResolveOptionalDependencySatisfiedWhenAlreadyPresent(t *testing.T) {
	// The optional target is already part of the resolution via a required
	// path; its optional constraint is still merged and the target version
	// moves down to satisfy both.
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", dep("shared"), dep("a")),
		ver("a", "1.0.0", ComponentDependency{ID: "shared", Constraint: "<=1.0.0", Optional: true}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "3.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	if got := res.Components["shared"].Version; got != "1.0.0" {
		t.Errorf("shared Version = %q, want 1.0.0 (optional constraint merged)", got)
	}
	a := res.Components["a"]
	want := []ResolvedDependency{{ID: "shared", Version: "1.0.0", Constraint: "<=1.0.0", Optional: true}}
	if !reflect.DeepEqual(a.Dependencies, want) {
		t.Errorf("a.Dependencies = %+v, want %+v (optional resolved with its constraint)", a.Dependencies, want)
	}
}

func TestResolveOptionalDependencyConflictWithPresentTargetDropped(t *testing.T) {
	// A conflicting optional constraint on an already-present target is dropped
	// without disturbing the target, and the dependency does not appear in the
	// result even though its target stays in the resolution via another path.
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", ComponentDependency{ID: "shared", Constraint: ">=2.0.0"}, dep("a")),
		ver("a", "1.0.0", ComponentDependency{ID: "shared", Constraint: "<=1.0.0", Optional: true}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	if got := res.Components["shared"].Version; got != "2.0.0" {
		t.Errorf("shared Version = %q, want 2.0.0 (untouched by the dropped optional)", got)
	}
	if a := res.Components["a"]; len(a.Dependencies) != 0 {
		t.Errorf("a.Dependencies = %+v, want none (conflicting optional dropped)", a.Dependencies)
	}
}

func TestResolveSelectionMovesDownWhenConstraintsAccumulate(t *testing.T) {
	// shared is picked at its highest version first, then a dependent's
	// constraint shrinks the candidate set and the selection moves down.
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", dep("shared"), dep("a")),
		ver("a", "1.0.0", ComponentDependency{ID: "shared", Constraint: "<2.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.5.0"},
			ComponentVersion{Version: "3.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	if got := res.Components["shared"].Version; got != "1.0.0" {
		t.Errorf("shared Version = %q, want 1.0.0 (selection moved down under merged constraints)", got)
	}
}

func TestResolveTargetIncompatibility(t *testing.T) {
	target := Target{Platform: OSLinux}
	components := []Component{
		{ID: "win_only", Versions: ComponentVersions{{Version: "1.0.0"}}, SupportedOS: []OS{OSWin32}},
		{ID: "any", Versions: ComponentVersions{{Version: "1.0.0"}}, SupportedOS: []OS{OSLinux}},
	}
	r := mustResolver(t, components)

	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "win_only"}}, Target: target})
	if !errors.Is(err, ErrIncompatibleTarget) {
		t.Fatalf("err = %v, want ErrIncompatibleTarget for a requested incompatible component", err)
	}

	// A compatible component resolves normally under the same target.
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "any"}}, Target: target})
	if got := res.Components["any"].Version; got != "1.0.0" {
		t.Errorf("any Version = %q, want 1.0.0", got)
	}
}

func TestResolveRequiredIncompatibleDependencyFails(t *testing.T) {
	target := Target{Platform: OSLinux}
	r := mustResolver(t, []Component{
		{ID: "root", Versions: ComponentVersions{{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "win_only"}}}}},
		{ID: "win_only", Versions: ComponentVersions{{Version: "1.0.0"}}, SupportedOS: []OS{OSWin32}},
	})
	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}, Target: target})
	if !errors.Is(err, ErrIncompatibleTarget) {
		t.Fatalf("err = %v, want ErrIncompatibleTarget for a required incompatible dependency", err)
	}
}

func TestResolveOptionalIncompatibleDependencyDropped(t *testing.T) {
	target := Target{Platform: OSLinux}
	r := mustResolver(t, []Component{
		{ID: "root", Versions: ComponentVersions{{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "win_only", Optional: true}}}}},
		{ID: "win_only", Versions: ComponentVersions{{Version: "1.0.0"}}, SupportedOS: []OS{OSWin32}},
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}, Target: target})
	if _, ok := res.Components["win_only"]; ok {
		t.Errorf("win_only should be dropped as an incompatible optional dependency")
	}
}

func TestResolveGameIncompatibility(t *testing.T) {
	target := Target{Game: Game{ID: "cstrike"}}
	r := mustResolver(t, []Component{
		{ID: "valve_only", Versions: ComponentVersions{{Version: "1.0.0"}}, Games: []string{"valve"}},
	})
	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "valve_only"}}, Target: target})
	if !errors.Is(err, ErrIncompatibleTarget) {
		t.Fatalf("err = %v, want ErrIncompatibleTarget", err)
	}
}

func TestResolveCycleFailsDeterministically(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("a", "1.0.0", dep("b")),
		ver("b", "1.0.0", dep("a")),
	})
	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "a"}}})
	if !errors.Is(err, ErrDependencyCycle) {
		t.Fatalf("err = %v, want ErrDependencyCycle", err)
	}
	if !strings.Contains(err.Error(), "a -> b -> a") {
		t.Errorf("err = %q, want the cycle path for context", err)
	}
}

func TestResolveSelfDependencyFails(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("a", "1.0.0", dep("a")),
	})
	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "a"}}})
	if !errors.Is(err, ErrDependencyCycle) {
		t.Fatalf("err = %v, want ErrDependencyCycle for a self-dependency", err)
	}
}

func TestResolveCycleNotReachedByRequestIsIgnored(t *testing.T) {
	// A cycle elsewhere in the catalog must not fail a resolution that does
	// not reach it.
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", dep("leaf")),
		ver("leaf", "1.0.0"),
		ver("x", "1.0.0", dep("y")),
		ver("y", "1.0.0", dep("x")),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})
	if got := res.Order; !reflect.DeepEqual(got, []string{"leaf", "root"}) {
		t.Errorf("Order = %v, want [leaf root] (unreachable cycle ignored)", got)
	}
}

func TestResolveUnsatisfiableConstraintSystem(t *testing.T) {
	// Two required dependencies constrain a shared component with disjoint
	// constraints, so no candidate version survives the merge.
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", dep("a"), dep("b")),
		ver("a", "1.0.0", ComponentDependency{ID: "shared", Constraint: ">=3.0.0"}),
		ver("b", "1.0.0", ComponentDependency{ID: "shared", Constraint: "<2.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "4.0.0"},
		),
	})
	err := resolveErr(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})
	if !errors.Is(err, ErrUnsatisfiable) {
		t.Fatalf("err = %v, want ErrUnsatisfiable", err)
	}
}

func TestResolveDeterministic(t *testing.T) {
	components := []Component{
		ver("root", "1.0.0", dep("a"), dep("b")),
		ver("a", "1.0.0", ComponentDependency{ID: "shared", Constraint: ">=2.0.0"}),
		ver("b", "1.0.0", ComponentDependency{ID: "shared", Constraint: "<3.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.5.0"},
			ComponentVersion{Version: "2.0.0"},
		),
	}
	r := mustResolver(t, components)
	req := ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}}
	first := mustResolve(t, r, req)
	for i := 0; i < 5; i++ {
		got := mustResolve(t, r, req)
		if !reflect.DeepEqual(got, first) {
			t.Fatalf("run %d differs: %+v vs %+v", i, got, first)
		}
	}
}

func TestResolveQualifiedIDs(t *testing.T) {
	r := mustResolver(t, []Component{
		{ID: "app", CatalogID: "csdm", Versions: ComponentVersions{{Version: "1.0.0", Dependencies: []ComponentDependency{{ID: "csdm:shared"}}}}},
		{ID: "shared", CatalogID: "csdm", Versions: ComponentVersions{{Version: "2.0.0"}}},
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "csdm:app"}}})

	if got := res.Components["csdm:app"].Version; got != "1.0.0" {
		t.Errorf("csdm:app Version = %q, want 1.0.0", got)
	}
	if got := res.Components["csdm:shared"].Version; got != "2.0.0" {
		t.Errorf("csdm:shared Version = %q, want 2.0.0", got)
	}
	if got, wantOrder := res.Order, []string{"csdm:shared", "csdm:app"}; !reflect.DeepEqual(got, wantOrder) {
		t.Errorf("Order = %v, want %v (qualified ids preserved)", got, wantOrder)
	}
}

func TestResolveDependencyRequirementTracksConstraint(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("app", "1.0.0", ComponentDependency{ID: "shared", Constraint: "^2.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
			ComponentVersion{Version: "3.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "app"}}})
	app := res.Components["app"]
	want := []ResolvedDependency{{ID: "shared", Version: "2.0.0", Constraint: "^2.0.0"}}
	if !reflect.DeepEqual(app.Dependencies, want) {
		t.Errorf("app.Dependencies = %+v, want %+v", app.Dependencies, want)
	}
}

func TestResolveInvalidConstraintReferenceFails(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("app", "1.0.0", ComponentDependency{ID: "shared", Constraint: "not a constraint"}),
		ver("shared", "1.0.0"),
	})
	_, err := r.Resolve(ResolutionRequest{Requirements: []VersionRequirement{{ID: "app"}}})
	if err == nil {
		t.Fatal("Resolve: expected an error for an invalid constraint reference")
	}
}

func TestResolveExplanationOriginRequested(t *testing.T) {
	r := mustResolver(t, []Component{testComponent("rehlds")})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "rehlds"}}})

	expl, ok := res.Explanations["rehlds"]
	if !ok {
		t.Fatal("Explanations missing rehlds")
	}
	if expl.Origin != OriginRequested {
		t.Errorf("Origin = %v, want OriginRequested", expl.Origin)
	}
}

func TestResolveExplanationOriginRequiredDependency(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("app", "1.0.0", dep("reapi")),
		ver("reapi", "1.0.0", dep("metamod_r")),
		ver("metamod_r", "1.0.0"),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "app"}}})

	cases := []struct {
		id   string
		want ComponentOrigin
	}{
		{"app", OriginRequested},
		{"reapi", OriginRequiredDependency},
		{"metamod_r", OriginRequiredDependency},
	}
	for _, tc := range cases {
		expl, ok := res.Explanations[tc.id]
		if !ok {
			t.Errorf("Explanations missing %s", tc.id)
			continue
		}
		if expl.Origin != tc.want {
			t.Errorf("%s Origin = %v, want %v", tc.id, expl.Origin, tc.want)
		}
	}
}

func TestResolveExplanationOriginOptionalDependency(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", ComponentDependency{ID: "plugin", Optional: true}),
		ver("plugin", "1.0.0"),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	expl, ok := res.Explanations["plugin"]
	if !ok {
		t.Fatal("Explanations missing plugin")
	}
	if expl.Origin != OriginOptionalDependency {
		t.Errorf("Origin = %v, want OriginOptionalDependency", expl.Origin)
	}
}

func TestResolveExplanationReasonPinned(t *testing.T) {
	r := mustResolver(t, []Component{
		multi("comp",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
			ComponentVersion{Version: "3.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "comp", Version: "1.0.0"}}})

	expl := res.Explanations["comp"]
	if expl.Reason != ReasonPinned {
		t.Errorf("Reason = %v, want ReasonPinned", expl.Reason)
	}
}

func TestResolveExplanationReasonHighestSemver(t *testing.T) {
	r := mustResolver(t, []Component{
		multi("reapi",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.5.0"},
			ComponentVersion{Version: "2.4.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "reapi"}}})

	expl := res.Explanations["reapi"]
	if expl.Reason != ReasonHighestSemver {
		t.Errorf("Reason = %v, want ReasonHighestSemver", expl.Reason)
	}
}

func TestResolveExplanationReasonHighestNonSemver(t *testing.T) {
	r := mustResolver(t, []Component{
		multi("rehlds",
			ComponentVersion{Version: "4.x"},
			ComponentVersion{Version: "3.8.1.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "rehlds"}}})

	expl := res.Explanations["rehlds"]
	if expl.Reason != ReasonHighestNonSemver {
		t.Errorf("Reason = %v, want ReasonHighestNonSemver", expl.Reason)
	}
}

func TestResolveExplanationReasonImplicitLatest(t *testing.T) {
	r := mustResolver(t, []Component{testComponent("rehlds")})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "rehlds"}}})

	expl := res.Explanations["rehlds"]
	if expl.Reason != ReasonImplicitLatest {
		t.Errorf("Reason = %v, want ReasonImplicitLatest", expl.Reason)
	}
}

func TestResolveExplanationMergedConstraint(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", dep("a"), dep("b")),
		ver("a", "1.0.0", ComponentDependency{ID: "shared", Constraint: ">=2.0.0"}),
		ver("b", "1.0.0", ComponentDependency{ID: "shared", Constraint: "<3.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
			ComponentVersion{Version: "2.5.0"},
			ComponentVersion{Version: "3.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	expl := res.Explanations["shared"]
	if expl.MergedConstraint == "" {
		t.Error("MergedConstraint is empty, want >=2.0.0, <3.0.0")
	}
	if !strings.Contains(expl.MergedConstraint, ">=2.0.0") || !strings.Contains(expl.MergedConstraint, "<3.0.0") {
		t.Errorf("MergedConstraint = %q, want both >=2.0.0 and <3.0.0", expl.MergedConstraint)
	}
}

func TestResolveExplanationRejectedYanked(t *testing.T) {
	r := mustResolver(t, []Component{
		{ID: "comp", Versions: ComponentVersions{
			{Version: "1.0.0"},
			{Version: "2.0.0", Yanked: true},
			{Version: "3.0.0"},
		}},
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "comp"}}})

	expl := res.Explanations["comp"]
	if len(expl.RejectedCandidates) == 0 {
		t.Fatal("RejectedCandidates is empty, want yanked 2.0.0")
	}
	found := false
	for _, rc := range expl.RejectedCandidates {
		if rc.Version == "2.0.0" && rc.Reason == "yanked" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("RejectedCandidates = %+v, want a yanked 2.0.0 entry", expl.RejectedCandidates)
	}
}

func TestResolveExplanationRejectedConstraintMismatch(t *testing.T) {
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", ComponentDependency{ID: "shared", Constraint: ">=2.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
			ComponentVersion{Version: "3.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	expl := res.Explanations["shared"]
	found := false
	for _, rc := range expl.RejectedCandidates {
		if rc.Version == "1.0.0" && rc.Reason == "constraint-mismatch" {
			if rc.Constraint != ">=2.0.0" {
				t.Errorf("RejectedCandidate.Constraint = %q, want >=2.0.0", rc.Constraint)
			}
			found = true
			break
		}
	}
	if !found {
		t.Errorf("RejectedCandidates = %+v, want a constraint-mismatch 1.0.0 entry", expl.RejectedCandidates)
	}
}

func TestResolveExplanationRejectedLowerRanked(t *testing.T) {
	r := mustResolver(t, []Component{
		multi("comp",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.5.0"},
			ComponentVersion{Version: "2.4.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "comp"}}})

	expl := res.Explanations["comp"]
	lowerRanked := 0
	for _, rc := range expl.RejectedCandidates {
		if rc.Reason == "lower-ranked" {
			lowerRanked++
		}
	}
	if lowerRanked < 2 {
		t.Errorf("expected at least 2 lower-ranked rejections, got %d (candidates: %+v)", lowerRanked, expl.RejectedCandidates)
	}
}

func TestResolveExplanationNoRejectedForLatestOnly(t *testing.T) {
	r := mustResolver(t, []Component{testComponent("rehlds")})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "rehlds"}}})

	expl := res.Explanations["rehlds"]
	if len(expl.RejectedCandidates) != 0 {
		t.Errorf("RejectedCandidates = %+v, want empty for latest-only", expl.RejectedCandidates)
	}
}

func TestResolveExplanationsDeterministic(t *testing.T) {
	components := []Component{
		ver("root", "1.0.0", dep("shared")),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
		),
	}
	r := mustResolver(t, components)
	req := ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}}
	first := mustResolve(t, r, req)
	for i := 0; i < 5; i++ {
		got := mustResolve(t, r, req)
		if !reflect.DeepEqual(got.Explanations, first.Explanations) {
			t.Fatalf("run %d explanations differ", i)
		}
	}
}

func TestComponentOriginString(t *testing.T) {
	cases := []struct {
		origin ComponentOrigin
		want   string
	}{
		{OriginRequested, "requested"},
		{OriginRequiredDependency, "required-dependency"},
		{OriginOptionalDependency, "optional-dependency"},
		{OriginUnknown, "unknown"},
		{ComponentOrigin(99), "unknown"},
	}
	for _, tc := range cases {
		if got := tc.origin.String(); got != tc.want {
			t.Errorf("ComponentOrigin(%d).String() = %q, want %q", tc.origin, got, tc.want)
		}
	}
}

func TestSelectionReasonString(t *testing.T) {
	cases := []struct {
		reason SelectionReason
		want   string
	}{
		{ReasonPinned, "pinned"},
		{ReasonHighestSemver, "highest-semver"},
		{ReasonHighestNonSemver, "highest-non-semver"},
		{ReasonImplicitLatest, "implicit-latest"},
		{ReasonUnknown, "unknown"},
		{SelectionReason(99), "unknown"},
	}
	for _, tc := range cases {
		if got := tc.reason.String(); got != tc.want {
			t.Errorf("SelectionReason(%d).String() = %q, want %q", tc.reason, got, tc.want)
		}
	}
}

func TestResolveExplanationRejectedCandidatesAreRelativeToWinner(t *testing.T) {
	// Three viable candidates: 1.0.0, 2.5.0, 2.4.0. The winner is 2.5.0.
	// Both 1.0.0 and 2.4.0 should be "lower-ranked"; the rejected list
	// must NOT contain an intermediate "2.5.0 rejected as lower-ranked"
	// entry (which the old incremental approach produced).
	r := mustResolver(t, []Component{
		multi("comp",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.5.0"},
			ComponentVersion{Version: "2.4.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "comp"}}})

	expl := res.Explanations["comp"]
	if got := res.Components["comp"].Version; got != "2.5.0" {
		t.Fatalf("Version = %q, want 2.5.0", got)
	}
	// All rejected entries must reference versions other than the winner.
	for _, rc := range expl.RejectedCandidates {
		if rc.Version == "2.5.0" {
			t.Errorf("winner 2.5.0 must not appear in RejectedCandidates (got %+v)", expl.RejectedCandidates)
		}
	}
	// Exactly two lower-ranked rejections.
	lowerRanked := 0
	for _, rc := range expl.RejectedCandidates {
		if rc.Reason == "lower-ranked" {
			lowerRanked++
		}
	}
	if lowerRanked != 2 {
		t.Errorf("lower-ranked count = %d, want 2 (candidates: %+v)", lowerRanked, expl.RejectedCandidates)
	}
}

func TestResolveExplanationRejectedWithYankedAndMismatch(t *testing.T) {
	// Versions: 1.0.0 (yanked), 2.0.0 (constraint-mismatch), 3.0.0 (winner).
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", ComponentDependency{ID: "comp", Constraint: ">=3.0.0"}),
		{ID: "comp", Versions: ComponentVersions{
			{Version: "1.0.0", Yanked: true},
			{Version: "2.0.0"},
			{Version: "3.0.0"},
			{Version: "4.0.0"},
		}},
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	expl := res.Explanations["comp"]
	if got := res.Components["comp"].Version; got != "4.0.0" {
		t.Fatalf("Version = %q, want 4.0.0", got)
	}
	// The winner must not appear in rejected.
	for _, rc := range expl.RejectedCandidates {
		if rc.Version == "4.0.0" {
			t.Errorf("winner 4.0.0 must not appear in RejectedCandidates")
		}
	}
	// Verify the specific rejection reasons.
	byVer := make(map[string]string, len(expl.RejectedCandidates))
	for _, rc := range expl.RejectedCandidates {
		byVer[rc.Version] = rc.Reason
	}
	if byVer["1.0.0"] != "yanked" {
		t.Errorf("1.0.0 reason = %q, want yanked", byVer["1.0.0"])
	}
	if byVer["2.0.0"] != "constraint-mismatch" {
		t.Errorf("2.0.0 reason = %q, want constraint-mismatch", byVer["2.0.0"])
	}
}

func TestResolveExplanationReasonRecordedDuringResolution(t *testing.T) {
	// Verify that the reason is set by the resolver itself, not inferred
	// after the fact, by checking a constraint-moving-down scenario.
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", dep("shared"), dep("a")),
		ver("a", "1.0.0", ComponentDependency{ID: "shared", Constraint: "<2.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.5.0"},
			ComponentVersion{Version: "3.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	if got := res.Components["shared"].Version; got != "1.0.0" {
		t.Fatalf("shared Version = %q, want 1.0.0", got)
	}
	expl := res.Explanations["shared"]
	if expl.Reason != ReasonHighestSemver {
		t.Errorf("shared Reason = %v, want ReasonHighestSemver (1.0.0 parses as SemVer)", expl.Reason)
	}
}

func TestResolveExplanationConstraintSourcesDiamond(t *testing.T) {
	// A → C >= 2, B → C < 3. The explanation for C must record both
	// constraint sources so a dry-run can explain "why is this constraint active?".
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", dep("a"), dep("b")),
		ver("a", "1.0.0", ComponentDependency{ID: "shared", Constraint: ">=2.0.0"}),
		ver("b", "1.0.0", ComponentDependency{ID: "shared", Constraint: "<3.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
			ComponentVersion{Version: "2.5.0"},
			ComponentVersion{Version: "3.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	expl := res.Explanations["shared"]
	if len(expl.ConstraintSources) != 2 {
		t.Fatalf("ConstraintSources = %d, want 2 (a and b)", len(expl.ConstraintSources))
	}
	// Verify both sources are present (order: a then b by discovery order).
	srcMap := make(map[string]string, len(expl.ConstraintSources))
	for _, cs := range expl.ConstraintSources {
		srcMap[cs.From] = cs.Constraint
	}
	if srcMap["a"] != ">=2.0.0" {
		t.Errorf("ConstraintSource from a = %q, want >=2.0.0", srcMap["a"])
	}
	if srcMap["b"] != "<3.0.0" {
		t.Errorf("ConstraintSource from b = %q, want <3.0.0", srcMap["b"])
	}
}

func TestResolveExplanationConstraintSourcesEmptyForDirectRequest(t *testing.T) {
	// A directly requested component with no constraint sources should
	// have an empty ConstraintSources slice.
	r := mustResolver(t, []Component{
		ver("root", "1.0.0", ComponentDependency{ID: "shared", Constraint: "^2.0.0"}),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	// root itself: directly requested, no constraint sources.
	rootExpl := res.Explanations["root"]
	if len(rootExpl.ConstraintSources) != 0 {
		t.Errorf("root ConstraintSources = %+v, want empty for direct request", rootExpl.ConstraintSources)
	}
	// shared: pulled in by root with constraint ^2.0.0.
	sharedExpl := res.Explanations["shared"]
	if len(sharedExpl.ConstraintSources) != 1 {
		t.Fatalf("shared ConstraintSources = %d, want 1", len(sharedExpl.ConstraintSources))
	}
	if sharedExpl.ConstraintSources[0].From != "root" {
		t.Errorf("shared ConstraintSources[0].From = %q, want root", sharedExpl.ConstraintSources[0].From)
	}
	if sharedExpl.ConstraintSources[0].Constraint != "^2.0.0" {
		t.Errorf("shared ConstraintSources[0].Constraint = %q, want ^2.0.0", sharedExpl.ConstraintSources[0].Constraint)
	}
}

func TestResolveExplanationConstraintSourcesDeduplicated(t *testing.T) {
	// Two identical constraints from the same parent should appear only once.
	r := mustResolver(t, []Component{
		ver("root", "1.0.0",
			ComponentDependency{ID: "shared", Constraint: ">=2.0.0"},
			ComponentDependency{ID: "shared", Constraint: ">=2.0.0"},
		),
		multi("shared",
			ComponentVersion{Version: "1.0.0"},
			ComponentVersion{Version: "2.0.0"},
		),
	})
	res := mustResolve(t, r, ResolutionRequest{Requirements: []VersionRequirement{{ID: "root"}}})

	expl := res.Explanations["shared"]
	if len(expl.ConstraintSources) != 1 {
		t.Errorf("ConstraintSources = %d, want 1 (deduplicated)", len(expl.ConstraintSources))
	}
}

func TestConstraintSourceString(t *testing.T) {
	cs := ConstraintSource{From: "a", Constraint: ">=2.0.0"}
	if cs.From != "a" || cs.Constraint != ">=2.0.0" {
		t.Errorf("ConstraintSource = %+v", cs)
	}
}
