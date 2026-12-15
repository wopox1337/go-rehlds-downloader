package entity

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/version"
)

// VersionRequirement is an explicit requirement of a ResolutionRequest: a
// component id (bare or catalog-qualified) plus an optional exact version pin
// and/or constraint reference.
type VersionRequirement struct {
	// ID is the effective component id to resolve (e.g. "rehlds" or
	// "csdm:csdm_mod").
	ID string
	// Version pins the exact catalog version id to select. An empty version
	// lets the selection policy choose the latest matching version. A pin is
	// never silently overridden: it fails the resolution when it conflicts
	// with the merged constraints.
	Version string
	// Constraint optionally constrains the versions the selection policy may
	// choose from, using the syntax documented by the SemVer layer ("" = any
	// version). It participates in constraint merging like any other
	// contribution: unsatisfiable combinations fail with ErrUnsatisfiable.
	Constraint string
	// Source is an optional provenance label for diagnostics (e.g.
	// "profile:csdm" or "manifest"). It is carried into the resolution
	// explanation's constraint sources; it never affects selection semantics.
	Source string
}

// ResolutionRequest is the input to Resolver.Resolve.
type ResolutionRequest struct {
	// Requirements are the explicit component requirements, in order.
	Requirements []VersionRequirement
	// Target filters the resolvable components by game/platform compatibility
	// (Target); an empty target applies no filter.
	Target Target
}

// ResolvedDependency is one requirement of a resolved component together with
// the concrete version it resolved to. Optional dependencies that could not be
// satisfied are dropped from the resolution and do not appear here.
type ResolvedDependency struct {
	// ID is the dependency's effective component id.
	ID string
	// Version is the version selected for the dependency ("" for a
	// latest-only dependency).
	Version string
	// Constraint is the constraint reference that was applied ("" = any).
	Constraint string
	// Optional reports whether the dependency is optional.
	Optional bool
}

// ResolvedComponent is one component of a Resolution: the selected version and
// the resolved requirements of that version.
type ResolvedComponent struct {
	// ID is the effective (possibly catalog-qualified) component id.
	ID string
	// Version is the selected catalog version id. It is empty for latest-only
	// components (no declared versions), whose implicit latest version is
	// selected.
	Version string
	// Pinned reports whether the version was fixed by an explicit request pin
	// rather than chosen by the selection policy.
	Pinned bool
	// Dependencies lists the selected version's requirements resolved to their
	// concrete versions, in declaration order. Dropped optional dependencies
	// are absent.
	Dependencies []ResolvedDependency
}

// ComponentOrigin describes how a component entered the resolution: requested
// directly by the caller, pulled in as a required dependency, or included as
// an optional dependency that resolved cleanly.
type ComponentOrigin int

const (
	// OriginUnknown is the zero value; never set in a valid resolution.
	OriginUnknown ComponentOrigin = iota
	// OriginRequested marks a component the caller explicitly required.
	OriginRequested
	// OriginRequiredDependency marks a component pulled in as a required
	// (non-optional) dependency of another resolved component.
	OriginRequiredDependency
	// OriginOptionalDependency marks a component included as an optional
	// dependency whose subtree resolved cleanly.
	OriginOptionalDependency
)

// String returns a human-readable label for the origin.
func (o ComponentOrigin) String() string {
	switch o {
	case OriginRequested:
		return "requested"
	case OriginRequiredDependency:
		return "required-dependency"
	case OriginOptionalDependency:
		return "optional-dependency"
	default:
		return "unknown"
	}
}

// SelectionReason describes why a particular version was chosen for a component.
type SelectionReason int

const (
	// ReasonUnknown is the zero value; never set in a valid resolution.
	ReasonUnknown SelectionReason = iota
	// ReasonPinned means the version was fixed by an explicit request pin.
	ReasonPinned
	// ReasonHighestSemver means the highest SemVer version satisfying the
	// merged constraint was selected.
	ReasonHighestSemver
	// ReasonHighestNonSemver means no declared version parsed as SemVer; the
	// newest non-SemVer version (first in descending catalog order) was selected.
	ReasonHighestNonSemver
	// ReasonImplicitLatest means the component has no declared versions; its
	// implicit latest version was selected (constraints are assumed satisfied).
	ReasonImplicitLatest
)

// String returns a human-readable label for the selection reason.
func (r SelectionReason) String() string {
	switch r {
	case ReasonPinned:
		return "pinned"
	case ReasonHighestSemver:
		return "highest-semver"
	case ReasonHighestNonSemver:
		return "highest-non-semver"
	case ReasonImplicitLatest:
		return "implicit-latest"
	default:
		return "unknown"
	}
}

// RejectedCandidate records one version that was considered but not selected
// during resolution. It provides structured diagnostics for why a candidate
// was excluded so callers (dry-run, plan-preview) can explain resolution
// decisions without duplicating resolver logic.
type RejectedCandidate struct {
	// Version is the catalog version id that was considered.
	Version string
	// Reason explains why the candidate was excluded: "yanked", "constraint-mismatch",
	// "lower-ranked" or "unparseable".
	Reason string
	// Constraint is the merged constraint that was active when this candidate
	// was evaluated ("" = any). Only set for "constraint-mismatch" rejections.
	Constraint string
}

// ConstraintSource records one contributor to a component's merged constraint:
// the component that introduced the constraint and the constraint reference
// itself. Together they explain why a particular constraint is active.
type ConstraintSource struct {
	// From is the effective component id that introduced this constraint (the
	// dependent that declared the dependency). For direct requirements it is
	// the requirement's provenance Source label when one was supplied (e.g.
	// "profile:csdm"); empty for anonymous direct requirements.
	From string
	// Constraint is the constraint reference contributed by that component
	// ("" = any).
	Constraint string
}

// ComponentExplanation captures the structured context behind a resolved
// component's version selection. It is pure data — no presentation logic — so
// callers can render it however they prefer.
type ComponentExplanation struct {
	// Origin describes how the component entered the resolution.
	Origin ComponentOrigin
	// MergedConstraint is the AND of all constraint references contributed to
	// this component, deduplicated and sorted ("" = any version accepted).
	MergedConstraint string
	// Reason describes why the selected version was chosen.
	Reason SelectionReason
	// RejectedCandidates lists versions that were considered but excluded
	// relative to the final winner. Absent when no candidates were rejected
	// (e.g. latest-only components or pinned versions).
	RejectedCandidates []RejectedCandidate
	// ConstraintSources lists every unique (From, Constraint) pair that
	// contributed to MergedConstraint. For a direct user requirement the list
	// is empty (the caller already knows it requested the component). For a
	// dependency the list explains every dependent that imposed a constraint,
	// so a dry-run can answer "why is this constraint active?".
	ConstraintSources []ConstraintSource
}

// Resolution is the deterministic outcome of Resolver.Resolve: every component
// required by the request — directly or transitively — with its concrete
// selected version, plus an install-friendly component order.
type Resolution struct {
	// Components maps every resolved component id to its resolved version.
	Components map[string]ResolvedComponent
	// Order lists the resolved component ids in install order (dependencies
	// before dependents), deterministic and free of cycles.
	Order []string
	// Explanations maps every resolved component id to its structured
	// resolution context. Callers use this to explain version decisions and
	// dependency origins without duplicating resolver logic. Absent entries
	// indicate a latest-only component with no version metadata.
	Explanations map[string]ComponentExplanation
}

// Resolver resolves component requirements against a fixed set of catalog
// components into a deterministic graph of concrete versions. It is pure
// domain logic: it performs no filesystem or network side effects; constraint
// evaluation happens through internal/domain/version.
//
// # Selection policy
//
//   - Every requirement on a component is merged into a single effective
//     constraint: the AND of all constraint references contributed by the
//     direct requirements and the selected versions of its dependents.
//     Contributions accumulate monotonically across selections (mirroring the
//     structural edge union of the DependencyGraph) so constraints are never
//     silently removed when a version changes.
//   - For each component the resolver selects the highest-ranked version among
//     the declared, non-yanked versions satisfying the merged constraint.
//     Versions that parse as SemVer are ranked by SemVer precedence (highest
//     wins); versions that do not parse rank below any parseable version and,
//     among themselves, by descending catalog order (the first declared wins,
//     i.e. the newest).
//   - A component without declared versions (legacy latest-only mode) resolves
//     to its implicit latest version. Constraints on it cannot be evaluated
//     and are assumed satisfied; a pin on it fails with ErrVersionNotFound.
//   - A pinned requirement is never silently replaced: the pinned version must
//     be declared, non-yanked and satisfy the merged constraints, otherwise
//     the resolution fails.
//   - Required dependencies must resolve; an unknown, incompatible or
//     unsatisfiable required dependency fails the resolution. Optional
//     dependencies are attempted and silently dropped when they cannot be
//     resolved.
//
// Resolve fails with ErrDependencyCycle when the resolved components form a
// dependency cycle (no install order exists), and with ErrUnsatisfiable when
// a merged constraint admits no candidate version.
type Resolver struct {
	components map[string]*Component
}

// NewResolver builds a resolver over the given components. Component ids are
// the effective (possibly catalog-qualified) ids and must be unique. It
// validates only the structural prerequisites — the declared version metadata
// is validated by ComponentVersions.Validate at catalog load time.
func NewResolver(components []Component) (*Resolver, error) {
	seen := make(map[string]bool, len(components))
	m := make(map[string]*Component, len(components))
	for i := range components {
		id := components[i].QualifiedID()
		if strings.TrimSpace(id) == "" {
			return nil, fmt.Errorf("resolver: component without an id")
		}
		if seen[id] {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateComponentID, id)
		}
		seen[id] = true
		m[id] = &components[i]
	}
	return &Resolver{components: m}, nil
}

// Component returns the catalog component registered under the effective
// (possibly catalog-qualified) id, reporting whether the id is known. It is
// used to translate a Resolution back into concrete components when building
// plans; a resolved id is always known to the resolver that produced it.
func (r *Resolver) Component(id string) (Component, bool) {
	c, ok := r.components[id]
	if !ok {
		return Component{}, false
	}
	return *c, true
}

// Resolve resolves the request against the catalog into a Resolution. See the
// Resolver type documentation for the selection policy and failure modes.
func (r *Resolver) Resolve(req ResolutionRequest) (Resolution, error) {
	s := &resolverState{
		r:              r,
		req:            req,
		pins:           make(map[string]string),
		present:        make(map[string]bool),
		initialized:    make(map[string]bool),
		selected:       make(map[string]string),
		contrib:        make(map[string]map[string]string),
		optionals:      make(map[string][]ComponentDependency),
		origin:         make(map[string]ComponentOrigin),
		mergedCons:     make(map[string]string),
		rejected:       make(map[string][]RejectedCandidate),
		reason:         make(map[string]SelectionReason),
		contribSources: make(map[string][]ConstraintSource),
	}
	if err := s.init(); err != nil {
		return Resolution{}, err
	}
	if err := s.converge(); err != nil {
		return Resolution{}, err
	}
	if err := s.resolveOptionals(); err != nil {
		return Resolution{}, err
	}
	if err := ValidateEngineCombination(s.selected); err != nil {
		return Resolution{}, err
	}
	return s.result()
}

// resolverState is the mutable working state of one Resolve run. All
// iteration is deterministic: components are processed in discovery order and
// ties in the selection policy are broken by declaration order.
type resolverState struct {
	r   *Resolver
	req ResolutionRequest

	pins        map[string]string                // component id -> pinned version (direct requirements only)
	order       []string                         // component ids in discovery order
	present     map[string]bool                  // membership in order (O(1) lookup)
	initialized map[string]bool                  // component has been selected at least once
	selected    map[string]string                // component id -> selected version ("" = implicit latest)
	contrib     map[string]map[string]string     // component id -> source key -> constraint reference
	optionals   map[string][]ComponentDependency // component id -> optional deps of its selected version

	// Resolution explanation tracking.
	origin         map[string]ComponentOrigin     // component id -> how it entered the resolution
	mergedCons     map[string]string              // component id -> last merged constraint snapshot
	rejected       map[string][]RejectedCandidate // component id -> excluded candidates (post-winner)
	reason         map[string]SelectionReason     // component id -> why this version was selected
	contribSources map[string][]ConstraintSource  // component id -> unique constraint sources (deduplicated by from+constraint)
}

// init seeds the state with the direct requirements and validates them:
// non-empty ids, known components, target compatibility and duplicate
// requests.
func (s *resolverState) init() error {
	if len(s.req.Requirements) == 0 {
		return ErrNoComponents
	}
	for i, req := range s.req.Requirements {
		if strings.TrimSpace(req.ID) == "" {
			return fmt.Errorf("requirement #%d has an empty component id", i)
		}
		c, ok := s.r.components[req.ID]
		if !ok {
			return fmt.Errorf("%w: %q", ErrUnknownComponent, req.ID)
		}
		if !c.CompatibleWithTarget(s.req.Target) {
			return fmt.Errorf("%w: %s", ErrIncompatibleTarget, c.IncompatibleReason(s.req.Target, nil))
		}
		if s.present[req.ID] {
			return fmt.Errorf("component %q is requested more than once", req.ID)
		}
		if err := s.addContribution(req.ID, "req:"+strconv.Itoa(i), req.Constraint, req.Source); err != nil {
			return err
		}
		if s.origin[req.ID] == OriginUnknown {
			s.origin[req.ID] = OriginRequested
		}
		if req.Version != "" {
			s.pins[req.ID] = req.Version
		}
	}
	return nil
}

// converge iterates the fixed point of the selection: picking the version of
// every present component under its merged constraints and feeding the picked
// version's required dependencies back as contributions. Constraints
// accumulate monotonically (they are never removed, mirroring the structural
// edge union of the DependencyGraph), so candidate sets only shrink and each
// component's selection can only move to a lower-ranked version; iteration
// therefore converges deterministically within a small number of rounds.
func (s *resolverState) converge() error {
	total := 0
	for _, c := range s.r.components {
		total += len(c.Versions) + 1
	}
	maxIter := total + len(s.r.components) + 4
	for iter := 0; iter < maxIter; iter++ {
		changed := false
		for _, id := range s.order {
			sel, err := s.pick(id)
			if err != nil {
				return err
			}
			if !s.initialized[id] || s.selected[id] != sel {
				if err := s.selectVersion(id, sel); err != nil {
					return fmt.Errorf("resolve %s: %w", id, err)
				}
				s.initialized[id] = true
				changed = true
			}
		}
		if !changed {
			return nil
		}
	}
	return fmt.Errorf("resolution did not converge after %d iterations", maxIter)
}

// pick selects the version of id under its merged constraints and optional
// pin, following the documented selection policy. The empty string is the
// implicit latest version of a latest-only component.
func (s *resolverState) pick(id string) (string, error) {
	c := s.r.components[id]
	joined := s.mergedConstraint(id)
	pin := s.pins[id]

	s.mergedCons[id] = joined

	if len(c.Versions) == 0 {
		if pin != "" {
			return "", fmt.Errorf("%w: %s has no declared versions to pin %q to", ErrVersionNotFound, id, pin)
		}
		s.reason[id] = ReasonImplicitLatest
		return "", nil
	}

	var cons version.Constraint
	any := joined == ""
	if !any {
		var err error
		cons, err = version.ParseConstraint(joined)
		if err != nil {
			return "", fmt.Errorf("resolve %s: %w", id, err)
		}
	}

	if pin != "" {
		s.reason[id] = ReasonPinned
		return s.pickPinned(c, pin, cons, any, joined)
	}

	// Collect viable candidates first, then select the winner, and
	// classify all rejected candidates relative to it. This makes the
	// explanation deterministic and easy for dry-run UX to consume.
	type viable struct {
		version ComponentVersion
		index   int
	}
	var candidates []viable
	var preRejected []RejectedCandidate // yanked / unparseable / constraint-mismatch
	for i, v := range c.Versions {
		if v.Yanked {
			preRejected = append(preRejected, RejectedCandidate{Version: v.Version, Reason: "yanked"})
			continue
		}
		if !any {
			pv, err := version.Parse(v.Version)
			if err != nil {
				preRejected = append(preRejected, RejectedCandidate{Version: v.Version, Reason: "unparseable"})
				continue
			}
			if !cons.Match(pv) {
				preRejected = append(preRejected, RejectedCandidate{Version: v.Version, Reason: "constraint-mismatch", Constraint: joined})
				continue
			}
		}
		candidates = append(candidates, viable{version: v, index: i})
	}
	if len(candidates) == 0 {
		if any {
			return "", fmt.Errorf("%w: %s has no installable version", ErrUnsatisfiable, id)
		}
		return "", fmt.Errorf("%w: %s under %q", ErrUnsatisfiable, id, joined)
	}

	// Select the winner by rank.
	best := candidates[0]
	for _, cand := range candidates[1:] {
		if rankGreater(cand.version.Version, cand.index, best.version.Version, best.index) {
			best = cand
		}
	}

	// Record the selection reason.
	if _, err := version.Parse(best.version.Version); err == nil {
		s.reason[id] = ReasonHighestSemver
	} else {
		s.reason[id] = ReasonHighestNonSemver
	}

	// Classify all non-yanked, parseable, satisfying candidates that
	// did not win as lower-ranked.
	var rejected []RejectedCandidate
	rejected = append(rejected, preRejected...)
	for _, cand := range candidates {
		if cand.index == best.index {
			continue
		}
		rejected = append(rejected, RejectedCandidate{Version: cand.version.Version, Reason: "lower-ranked"})
	}
	s.rejected[id] = rejected

	return best.version.Version, nil
}

// pickPinned validates a pinned version: it must be declared, non-yanked and
// satisfy the merged constraints.
func (s *resolverState) pickPinned(c *Component, pin string, cons version.Constraint, any bool, joined string) (string, error) {
	id := c.QualifiedID()
	var v ComponentVersion
	found := false
	for _, cand := range c.Versions {
		if cand.Version == pin {
			v, found = cand, true
			break
		}
	}
	if !found {
		return "", fmt.Errorf("%w: %s %q", ErrVersionNotFound, id, pin)
	}
	if v.Yanked {
		return "", fmt.Errorf("%w: %s %q", ErrVersionYanked, id, pin)
	}
	if !any {
		pv, err := version.Parse(pin)
		if err != nil || !cons.Match(pv) {
			return "", fmt.Errorf("%w: pinned %s %q conflicts with %q", ErrUnsatisfiable, id, pin, joined)
		}
	}
	return pin, nil
}

// selectVersion records the picked version of id and feeds its required
// dependencies into the state. Contributions accumulate across selections (see
// converge), so re-selecting a component never removes constraints already
// merged into its dependents.
func (s *resolverState) selectVersion(id, sel string) error {
	s.selected[id] = sel
	delete(s.optionals, id)

	c := s.r.components[id]
	if sel == "" {
		return nil // latest-only component declares no dependencies
	}
	var v ComponentVersion
	for _, cand := range c.Versions {
		if cand.Version == sel {
			v = cand
			break
		}
	}
	for j, dep := range v.Dependencies {
		key := "dep:" + id + ":" + sel + ":" + strconv.Itoa(j)
		if dep.Optional {
			s.optionals[id] = append(s.optionals[id], dep)
			continue
		}
		if err := s.addContribution(dep.ID, key, dep.Constraint, id); err != nil {
			return fmt.Errorf("%s %q requires %s: %w", id, sel, dep.ID, err)
		}
		if s.origin[dep.ID] == OriginUnknown {
			s.origin[dep.ID] = OriginRequiredDependency
		}
	}
	return nil
}

// addContribution merges one constraint reference into the state of a target
// component, registering the target when it is new. Unknown targets fail so a
// required dependency can never be silently dropped. fromParent is the
// effective component id that introduced the constraint (empty for direct user
// requirements).
func (s *resolverState) addContribution(target, key, constraint, fromParent string) error {
	if _, ok := s.r.components[target]; !ok {
		return fmt.Errorf("%w: %q", ErrUnknownComponent, target)
	}
	if c := s.r.components[target]; !c.CompatibleWithTarget(s.req.Target) {
		return fmt.Errorf("%w: %s", ErrIncompatibleTarget, c.IncompatibleReason(s.req.Target, nil))
	}
	if s.contrib[target] == nil {
		s.contrib[target] = make(map[string]string)
	}
	s.contrib[target][key] = constraint
	if !s.present[target] {
		s.present[target] = true
		s.order = append(s.order, target)
	}
	if constraint != "" {
		src := ConstraintSource{From: fromParent, Constraint: constraint}
		if !constraintSourceExists(s.contribSources[target], src) {
			s.contribSources[target] = append(s.contribSources[target], src)
		}
	}
	return nil
}

// constraintSourceExists reports whether the given source is already present in
// the slice (deduplicating by From+Constraint pair).
func constraintSourceExists(sources []ConstraintSource, needle ConstraintSource) bool {
	for _, s := range sources {
		if s.From == needle.From && s.Constraint == needle.Constraint {
			return true
		}
	}
	return false
}

// mergedConstraint returns the AND of all constraint references currently
// contributed to id, deduplicated and sorted (canonical order). The empty
// string matches every version ("any").
func (s *resolverState) mergedConstraint(id string) string {
	seen := make(map[string]bool)
	parts := make([]string, 0, len(s.contrib[id]))
	for _, c := range s.contrib[id] {
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		parts = append(parts, c)
	}
	sort.Strings(parts)
	return strings.Join(parts, ", ")
}

// resolveOptionals attempts the optional dependencies of every present
// component. An optional dependency is included when its subtree resolves
// cleanly and dropped (with its subtree) otherwise. An optional target that is
// already part of the resolution is re-constrained and re-converged — its
// constraint is still merged (and its version moved down when required), so a
// resolved optional dependency always satisfies its declared constraint.
// Iteration repeats until no optional inclusion changes the state, so
// optionals discovered through other inclusions are attempted too.
func (s *resolverState) resolveOptionals() error {
	for changed := true; changed; {
		changed = false
		for _, id := range s.order {
			for j, dep := range s.optionals[id] {
				key := s.optionalKey(id, j)
				if _, ok := s.contrib[dep.ID][key]; ok {
					continue // already merged in a previous pass
				}
				snap := s.snapshot()
				err := s.tryAddOptional(id, j, dep)
				if err != nil {
					s.restore(snap)
					continue // drop the optional dependency
				}
				changed = true
			}
		}
	}
	return nil
}

// tryAddOptional resolves one optional dependency subtree. It fails without
// touching the state on unknown, incompatible or unsatisfiable targets so the
// caller can drop the dependency.
func (s *resolverState) tryAddOptional(fromID string, j int, dep ComponentDependency) error {
	c, ok := s.r.components[dep.ID]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownComponent, dep.ID)
	}
	if !c.CompatibleWithTarget(s.req.Target) {
		return fmt.Errorf("%w: %s", ErrIncompatibleTarget, dep.ID)
	}
	if err := s.addContribution(dep.ID, s.optionalKey(fromID, j), dep.Constraint, fromID); err != nil {
		return err
	}
	if s.origin[dep.ID] == OriginUnknown {
		s.origin[dep.ID] = OriginOptionalDependency
	}
	return s.converge()
}

// optionalKey identifies the contribution of one optional dependency in
// contrib, stable across passes for a given selected version.
func (s *resolverState) optionalKey(fromID string, j int) string {
	return "opt:" + fromID + ":" + s.selected[fromID] + ":" + strconv.Itoa(j)
}

// result assembles the final Resolution and its install order. It fails with
// ErrDependencyCycle when the resolved components form a cycle.
func (s *resolverState) result() (Resolution, error) {
	res := Resolution{
		Components:   make(map[string]ResolvedComponent, len(s.order)),
		Explanations: make(map[string]ComponentExplanation, len(s.order)),
	}
	for _, id := range s.order {
		rc := ResolvedComponent{ID: id, Version: s.selected[id]}
		if _, ok := s.pins[id]; ok {
			rc.Pinned = true
		}
		if s.selected[id] != "" {
			c := s.r.components[id]
			var v ComponentVersion
			for _, cand := range c.Versions {
				if cand.Version == s.selected[id] {
					v = cand
					break
				}
			}
			for j, dep := range v.Dependencies {
				version, ok := s.selected[dep.ID]
				if !ok {
					continue // dropped optional dependency
				}
				if dep.Optional {
					if _, ok := s.contrib[dep.ID][s.optionalKey(id, j)]; !ok {
						continue // optional dropped; target present via another path
					}
				}
				rc.Dependencies = append(rc.Dependencies, ResolvedDependency{
					ID:         dep.ID,
					Version:    version,
					Constraint: dep.Constraint,
					Optional:   dep.Optional,
				})
			}
		}
		res.Components[id] = rc

		// Build explanation.
		expl := ComponentExplanation{
			Origin:             s.origin[id],
			MergedConstraint:   s.mergedCons[id],
			Reason:             s.reason[id],
			RejectedCandidates: s.rejected[id],
			ConstraintSources:  s.contribSources[id],
		}
		res.Explanations[id] = expl
	}

	order, err := s.installOrder()
	if err != nil {
		return Resolution{}, err
	}
	res.Order = order
	return res, nil
}

// installOrder returns the resolved component ids with dependencies first
// (reverse Kahn's algorithm; discovery order breaks ties). It fails with
// ErrDependencyCycle, wrapping one elementary cycle path, when the resolved
// graph contains a cycle.
func (s *resolverState) installOrder() ([]string, error) {
	indegree := make(map[string]int, len(s.order))
	for _, id := range s.order {
		indegree[id] = 0
	}
	for _, id := range s.order {
		for _, dep := range s.resolvedDeps(id) {
			if _, ok := indegree[dep]; ok {
				indegree[dep]++
			}
		}
	}

	queue := make([]string, 0, len(s.order))
	for _, id := range s.order {
		if indegree[id] == 0 {
			queue = append(queue, id)
		}
	}
	out := make([]string, 0, len(s.order))
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		out = append(out, u)
		for _, dep := range s.resolvedDeps(u) {
			if _, ok := indegree[dep]; ok {
				indegree[dep]--
				if indegree[dep] == 0 {
					queue = append(queue, dep)
				}
			}
		}
	}
	if len(out) != len(s.order) {
		return nil, fmt.Errorf("%w: %s", ErrDependencyCycle, strings.Join(s.findCycle(), " -> "))
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// resolvedDeps returns the dependency ids of id's selected version that are
// part of the resolution, in declaration order.
func (s *resolverState) resolvedDeps(id string) []string {
	sel := s.selected[id]
	if sel == "" {
		return nil
	}
	c := s.r.components[id]
	var v ComponentVersion
	for _, cand := range c.Versions {
		if cand.Version == sel {
			v = cand
			break
		}
	}
	var out []string
	for j, dep := range v.Dependencies {
		if dep.Optional {
			if _, ok := s.contrib[dep.ID][s.optionalKey(id, j)]; !ok {
				continue // optional dropped; target present via another path
			}
		}
		if s.present[dep.ID] {
			out = append(out, dep.ID)
		}
	}
	return out
}

// findCycle returns one elementary cycle of the resolved graph as a path from
// its entry point back to it (["a","b","a"] for a→b→a), deterministic in
// discovery order. It is only called when a cycle exists.
func (s *resolverState) findCycle() []string {
	index := make(map[string]int, len(s.order))
	for i, id := range s.order {
		index[id] = i
	}
	for _, start := range s.order {
		stack := []string{start}
		inStack := map[string]bool{start: true}
		var dfs func(u string) []string
		dfs = func(u string) []string {
			for _, w := range s.resolvedDeps(u) {
				if index[w] < index[start] {
					continue
				}
				if w == start {
					cycle := append([]string(nil), stack...)
					return append(cycle, start)
				}
				if inStack[w] {
					continue
				}
				stack = append(stack, w)
				inStack[w] = true
				if cycle := dfs(w); cycle != nil {
					return cycle
				}
				delete(inStack, w)
				stack = stack[:len(stack)-1]
			}
			return nil
		}
		if cycle := dfs(start); cycle != nil {
			return cycle
		}
	}
	return nil
}

// resolverSnapshot is a deep copy of the mutable state used to roll back
// failed optional-dependency attempts.
type resolverSnapshot struct {
	order          []string
	present        map[string]bool
	initialized    map[string]bool
	selected       map[string]string
	contrib        map[string]map[string]string
	optionals      map[string][]ComponentDependency
	origin         map[string]ComponentOrigin
	mergedCons     map[string]string
	rejected       map[string][]RejectedCandidate
	reason         map[string]SelectionReason
	contribSources map[string][]ConstraintSource
}

func (s *resolverState) snapshot() resolverSnapshot {
	return resolverSnapshot{
		order:          append([]string(nil), s.order...),
		present:        copyMap(s.present),
		initialized:    copyMap(s.initialized),
		selected:       copyMap(s.selected),
		contrib:        copyContrib(s.contrib),
		optionals:      copyOptionals(s.optionals),
		origin:         copyMap(s.origin),
		mergedCons:     copyMap(s.mergedCons),
		rejected:       copyRejected(s.rejected),
		reason:         copyMap(s.reason),
		contribSources: copyContribSources(s.contribSources),
	}
}

func (s *resolverState) restore(snap resolverSnapshot) {
	s.order = snap.order
	s.present = snap.present
	s.initialized = snap.initialized
	s.selected = snap.selected
	s.contrib = snap.contrib
	s.optionals = snap.optionals
	s.origin = snap.origin
	s.mergedCons = snap.mergedCons
	s.rejected = snap.rejected
	s.reason = snap.reason
	s.contribSources = snap.contribSources
}

func copyMap[V any](m map[string]V) map[string]V {
	out := make(map[string]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func copyContrib(in map[string]map[string]string) map[string]map[string]string {
	out := make(map[string]map[string]string, len(in))
	for k, m := range in {
		out[k] = copyMap(m)
	}
	return out
}

func copyOptionals(in map[string][]ComponentDependency) map[string][]ComponentDependency {
	out := make(map[string][]ComponentDependency, len(in))
	for k, deps := range in {
		out[k] = append([]ComponentDependency(nil), deps...)
	}
	return out
}

func copyRejected(in map[string][]RejectedCandidate) map[string][]RejectedCandidate {
	out := make(map[string][]RejectedCandidate, len(in))
	for k, c := range in {
		out[k] = append([]RejectedCandidate(nil), c...)
	}
	return out
}

func copyContribSources(in map[string][]ConstraintSource) map[string][]ConstraintSource {
	out := make(map[string][]ConstraintSource, len(in))
	for k, s := range in {
		out[k] = append([]ConstraintSource(nil), s...)
	}
	return out
}

// rankGreater reports whether version a declared at index ia ranks above
// version b declared at index ib under the deterministic selection policy:
// SemVer precedence decides between parseable versions, parseable versions
// rank above unparseable ones, and unparseable versions rank by descending
// catalog order (the first declared wins, i.e. the newest). Ties fall back to
// the later declaration.
func rankGreater(a string, ia int, b string, ib int) bool {
	pa, ea := version.Parse(a)
	pb, eb := version.Parse(b)
	switch {
	case ea == nil && eb == nil:
		return pa.Greater(pb) || (pa.Equal(pb) && ia > ib)
	case ea == nil:
		return true
	case eb == nil:
		return false
	default:
		return ia < ib
	}
}
