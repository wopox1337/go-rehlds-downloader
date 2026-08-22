package appservice

import (
	"errors"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
)

// Component describes a downloadable ReHLDS ecosystem package. It mirrors the
// catalog entry with plain types so embedded callers never need to touch
// internal packages. ID is the effective (possibly catalog-qualified) id.
type Component struct {
	ID          string
	Name        string
	Kind        string
	Games       []string
	SupportedOS []string
	Sources     []Source
	// Versions are the declared version-specific metadata of the component.
	// nil keeps the legacy latest-only behavior (the component resolves its
	// latest release and carries no version metadata).
	Versions []Version
	// CatalogID is the namespace of the catalog that contributed this
	// component (empty for the primary catalog).
	CatalogID string
}

// Version is one supported version of a component as declared in the catalog.
// It is metadata only — constraints and resolution happen in a later layer.
type Version struct {
	// ID is the logical version identifier declared in the catalog.
	ID string
	// Tag is the provider-specific release reference (e.g. a GitHub release
	// tag). An empty Tag means no provider release reference is declared for
	// this version — the caller must handle this at the provider boundary.
	Tag           string
	Name         string
	Dependencies []Dependency
	// Yanked marks the version as unavailable: it must not be installed.
	Yanked       bool
	YankedReason string
	Description  string
}

// Dependency is a version-specific dependency requirement: the component a
// version requires (optionally catalog-qualified), an optional version
// constraint reference ("" matches any version) and whether it is optional.
// The constraint is metadata only — evaluation happens during resolution.
type Dependency struct {
	ID         string
	Constraint string
	Optional   bool
}

// Catalog describes one source catalog composed into the effective catalog
// (provenance metadata for bots and alternative frontends).
type Catalog struct {
	// ID is the namespace that qualifies this catalog's component IDs when it
	// is composed as a secondary catalog ("" for the primary catalog).
	ID          string
	Name        string
	Version     string
	Description string
	// Source is the origin: a local path or HTTPS URL ("" for embedded).
	Source     string
	SourceKind string
}

// Game describes a target game the catalog knows how to install components
// for. ID is the canonical identifier used by --game and Target.GameID.
type Game struct {
	ID   string
	Name string
	// Dir is the game directory under the server root ("" falls back to ID).
	Dir string
}

// DisplayName returns the human-readable game name, falling back to the id.
func (g Game) DisplayName() string {
	if g.Name != "" {
		return g.Name
	}
	return g.ID
}

// GameDir returns the install directory of the game, defaulting to its id.
func (g Game) GameDir() string {
	if g.Dir != "" {
		return g.Dir
	}
	return g.ID
}

// Target describes the game/platform a caller wants to install for. Empty
// fields mean "no constraint" (any game / every platform).
type Target struct {
	GameID   string
	Platform string
}

// ComponentAvailability pairs a component with its compatibility against a
// target so frontends can render unavailable components as disabled instead
// of offering components that would fail at install time.
type ComponentAvailability struct {
	Component Component
	// Compatible is false when the component cannot be installed for the
	// target.
	Compatible bool
	// IncompatibilityReason explains why (e.g. "Counter-Strike 1.6 only");
	// empty when the component is compatible.
	IncompatibilityReason string
}

// Source is one downloadable archive of a component (per OS and/or variant).
type Source struct {
	Kind         string
	URL          string
	OS           string
	Variant      string
	AssetPattern string
}

// Release is the resolved latest release of a component source with its assets.
type Release struct {
	Tag    string
	Assets []Asset
}

// Asset is a single file attached to a release.
type Asset struct {
	Name string
	Size int64
	URL  string
}

// ResolveRequirement is one explicit component requirement of a ResolveRequest:
// an id (bare or catalog-qualified) plus an optional exact version pin.
type ResolveRequirement struct {
	// ID is the effective component id to resolve (e.g. "rehlds" or
	// "csdm:csdm_mod").
	ID string
	// Version pins the exact catalog version id to select. An empty version
	// lets the selection policy choose the latest matching version. A pin is
	// never silently overridden: it fails the resolution when it conflicts
	// with the merged constraints.
	Version string
	// Constraint optionally constrains selectable versions ("^2.0.0", "" =
	// any). It participates in constraint merging; unsatisfiable combinations
	// fail resolution with ErrUnsatisfiable.
	Constraint string
	// Source is an optional provenance label carried into resolution
	// diagnostics ("profile:csdm", "manifest"); never affects semantics.
	Source string
}

// ResolveRequest requests deterministic dependency resolution over the catalog.
// Requirements are the explicit components to resolve; TargetGame and TargetOS
// are optional compatibility filters (an empty target applies no filter).
type ResolveRequest struct {
	Requirements []ResolveRequirement
	TargetGame   string
	TargetOS     string
}

// ResolvedComponent is one component of a Resolution: the selected version and
// the resolved requirements of that version.
type ResolvedComponent struct {
	// ID is the effective (possibly catalog-qualified) component id.
	ID string
	// Version is the selected catalog version id ("" for a latest-only
	// component with no declared versions, whose implicit latest is selected).
	Version string
	// Pinned reports whether the version was fixed by an explicit request pin
	// rather than chosen by the selection policy.
	Pinned bool
	// Dependencies lists the selected version's requirements resolved to their
	// concrete versions, in declaration order. Dropped optional dependencies
	// are absent.
	Dependencies []ResolvedDependency
}

// ResolvedDependency is one requirement of a resolved component together with
// the concrete version it resolved to.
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

// Resolution is the deterministic outcome of Service.Resolve: every component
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

// ComponentOrigin describes how a component entered the resolution.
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

// SelectionReason describes why a particular version was chosen.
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
	// highest non-SemVer version (by declaration order) was selected.
	ReasonHighestNonSemver
	// ReasonImplicitLatest means the component has no declared versions; its
	// implicit latest version was selected.
	ReasonImplicitLatest
)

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
	// RejectedCandidates lists versions that were considered but excluded.
	// Absent when no candidates were rejected (e.g. latest-only components
	// or pinned versions).
	RejectedCandidates []RejectedCandidate
	// ConstraintSources lists every unique (From, Constraint) pair that
	// contributed to MergedConstraint. For a direct user requirement the list
	// is empty (the caller already knows it requested the component). For a
	// dependency the list explains every dependent that imposed a constraint.
	ConstraintSources []ConstraintSource
}

// ConstraintSource records one contributor to a component's merged constraint:
// the component that introduced the constraint and the constraint reference
// itself.
type ConstraintSource struct {
	// From is the effective component id that introduced this constraint. Empty
	// for direct user requirements.
	From string
	// Constraint is the constraint reference contributed by that component
	// ("" = any).
	Constraint string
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

// PlanRequest requests an explicit install plan for the given component IDs.
// TargetOS and TargetGame are optional constraints; when set, components that
// are not compatible with the target are rejected (ErrIncompatibleTarget)
// instead of being resolved.
//
// Requirements and ComponentIDs are two alternative inputs: Requirements
// resolves explicit version requirements through the dependency resolver first
// so the plan follows the deterministic resolved graph (dependencies first,
// each component carrying its selected version); ComponentIDs selects
// components directly (legacy latest-only behavior). When Requirements is set,
// ComponentIDs is ignored.
type PlanRequest struct {
	ComponentIDs []string
	// Requirements are explicit component requirements (ids plus optional
	// version pins) resolved through the dependency resolver before the plan
	// is built. The resolved set — including transitive dependencies — drives
	// the plan; a resolution failure aborts it (ErrUnknownComponent,
	// ErrUnsatisfiable, ErrDependencyCycle, ...).
	Requirements []ResolveRequirement
	TargetOS     string
	TargetGame   string
}

// Plan is an immutable description of everything a run will download and
// install, produced before any filesystem mutation. Component order follows
// the request; artifacts follow the catalog source order.
type Plan struct {
	Components []PlanComponent
}

// PlanComponent groups the artifacts and resolution failures of one component.
type PlanComponent struct {
	Component Component
	Artifacts []Artifact
	Failures  []SourceFailure
	// Err is a component-level resolution failure (e.g. no active sources).
	Err error
}

// Artifact is a single concrete file selected for download from a source.
type Artifact struct {
	Source  Source
	Name    string
	URL     string
	Size    int64
	Version string
	OS      string
}

// SourceFailure describes a source whose release/asset could not be resolved.
type SourceFailure struct {
	Source Source
	Err    error
}

// InstallRequest requests a full download+install run for the component IDs
// given. TargetOS and TargetGame are optional constraints; when set,
// incompatible components are rejected up front (ErrIncompatibleTarget).
// PreserveArchives keeps downloaded archives after installation; OutputPath
// overrides the runtime staging root (archives are saved there and installed
// files are materialized under its dist/ subdirectory). Empty OutputPath
// selects the service's default output directory.
//
// Requirements and ComponentIDs are two alternative inputs with the same
// semantics as PlanRequest.Requirements: when Requirements is set, ComponentIDs
// is ignored and the run follows the deterministic resolution order.
type InstallRequest struct {
	ComponentIDs []string
	// Requirements are explicit component requirements (ids plus optional
	// version pins) resolved through the dependency resolver before the plan
	// is built; see PlanRequest.Requirements.
	Requirements     []ResolveRequirement
	TargetOS         string
	TargetGame       string
	PreserveArchives bool
	OutputPath       string
}

// InstallResult is the structured outcome of an install run: one
// ComponentResult per requested component in request order. Err aggregates the
// per-component/archive failures (when any) so a single check surfaces a
// partial failure while the components slice keeps the detail.
type InstallResult struct {
	Components []ComponentResult
	Err        error
}

// ComponentResult holds the outcome of one component's download+install.
type ComponentResult struct {
	Component Component
	Archives  []ArchiveResult
	Err       error
}

// ArchiveResult holds the outcome of a single source download+install.
type ArchiveResult struct {
	Source    Source
	Artifact  Artifact
	SavedPath string
	Err       error
}

func fromComponent(c entity.Component) Component {
	out := Component{
		ID:          c.ID,
		Name:        c.Name,
		Kind:        string(c.Kind),
		Games:       append([]string(nil), c.Games...),
		SupportedOS: make([]string, 0, len(c.SupportedOS)),
		CatalogID:   c.CatalogID,
		Sources:     make([]Source, 0, len(c.Sources)),
	}
	for _, os := range c.SupportedOS {
		out.SupportedOS = append(out.SupportedOS, string(os))
	}
	for _, src := range c.Sources {
		out.Sources = append(out.Sources, fromSource(src))
	}
	if len(c.Versions) > 0 {
		out.Versions = make([]Version, 0, len(c.Versions))
		for _, v := range c.Versions {
			deps := make([]Dependency, 0, len(v.Dependencies))
			for _, d := range v.Dependencies {
				deps = append(deps, Dependency{ID: d.ID, Constraint: d.Constraint, Optional: d.Optional})
			}
			out.Versions = append(out.Versions, Version{
				ID:           v.Version,
				Tag:          v.Tag,
				Name:         v.Name,
				Dependencies: deps,
				Yanked:       v.Yanked,
				YankedReason: v.YankedReason,
				Description:  v.Description,
			})
		}
	}
	return out
}

func fromCatalog(c entity.Catalog) Catalog {
	return Catalog{
		ID:          c.ID,
		Name:        c.Name,
		Version:     c.Version,
		Description: c.Description,
		Source:      c.Source,
		SourceKind:  string(c.SourceKind),
	}
}

func fromGame(g entity.Game) Game {
	return Game{ID: g.ID, Name: g.Name, Dir: g.Dir}
}

func fromSource(s entity.ComponentSource) Source {
	return Source{
		Kind:         string(s.Kind),
		URL:          s.URL,
		OS:           string(s.OS),
		Variant:      s.Variant,
		AssetPattern: s.AssetPattern,
	}
}

func toSource(s Source) entity.ComponentSource {
	return entity.ComponentSource{
		Kind:         entity.SourceKind(s.Kind),
		URL:          s.URL,
		OS:           entity.OS(s.OS),
		Variant:      s.Variant,
		AssetPattern: s.AssetPattern,
	}
}

func fromArtifact(a entity.Artifact) Artifact {
	return Artifact{
		Source:  fromSource(a.Source),
		Name:    a.Name,
		URL:     a.URL,
		Size:    a.Size,
		Version: a.Version,
		OS:      string(a.OS),
	}
}

func fromRelease(r entity.Release) Release {
	out := Release{Tag: r.TagName, Assets: make([]Asset, 0, len(r.Assets))}
	for _, a := range r.Assets {
		out.Assets = append(out.Assets, Asset{Name: a.Name, Size: a.Size, URL: a.BrowserDownloadURL})
	}
	return out
}

func fromPlan(p entity.DownloadPlan) Plan {
	out := Plan{Components: make([]PlanComponent, 0, len(p.Components))}
	for _, cp := range p.Components {
		pc := PlanComponent{
			Component: fromComponent(cp.Component),
			Artifacts: make([]Artifact, 0, len(cp.Artifacts)),
			Failures:  make([]SourceFailure, 0, len(cp.Failures)),
			Err:       cp.Err,
		}
		for _, a := range cp.Artifacts {
			pc.Artifacts = append(pc.Artifacts, fromArtifact(a))
		}
		for _, f := range cp.Failures {
			pc.Failures = append(pc.Failures, SourceFailure{Source: fromSource(f.Source), Err: f.Err})
		}
		out.Components = append(out.Components, pc)
	}
	return out
}

func fromResults(results []download.Result) InstallResult {
	out := InstallResult{Components: make([]ComponentResult, 0, len(results))}
	var errs []error
	for _, r := range results {
		cr := ComponentResult{
			Component: fromComponent(r.Component),
			Err:       r.Err,
		}
		for _, ar := range r.Archives {
			cr.Archives = append(cr.Archives, ArchiveResult{
				Source:    fromSource(ar.Source),
				Artifact:  fromArtifact(ar.Artifact),
				SavedPath: ar.SavedPath,
				Err:       ar.Err,
			})
			if ar.Err != nil {
				errs = append(errs, ar.Err)
			}
		}
		if r.Err != nil {
			errs = append(errs, r.Err)
		}
		out.Components = append(out.Components, cr)
	}
	if len(errs) > 0 {
		out.Err = errors.Join(errs...)
	}
	return out
}

func fromResolution(r entity.Resolution) Resolution {
	out := Resolution{
		Components:   make(map[string]ResolvedComponent, len(r.Components)),
		Order:        append([]string(nil), r.Order...),
		Explanations: make(map[string]ComponentExplanation, len(r.Explanations)),
	}
	for id, rc := range r.Components {
		deps := make([]ResolvedDependency, 0, len(rc.Dependencies))
		for _, d := range rc.Dependencies {
			deps = append(deps, ResolvedDependency{
				ID:         d.ID,
				Version:    d.Version,
				Constraint: d.Constraint,
				Optional:   d.Optional,
			})
		}
		out.Components[id] = ResolvedComponent{ID: rc.ID, Version: rc.Version, Pinned: rc.Pinned, Dependencies: deps}
	}
	for id, expl := range r.Explanations {
		rejected := make([]RejectedCandidate, 0, len(expl.RejectedCandidates))
		for _, rc := range expl.RejectedCandidates {
			rejected = append(rejected, RejectedCandidate{
				Version:    rc.Version,
				Reason:     rc.Reason,
				Constraint: rc.Constraint,
			})
		}
		sources := make([]ConstraintSource, 0, len(expl.ConstraintSources))
		for _, cs := range expl.ConstraintSources {
			sources = append(sources, ConstraintSource{
				From:       cs.From,
				Constraint: cs.Constraint,
			})
		}
		out.Explanations[id] = ComponentExplanation{
			Origin:             ComponentOrigin(expl.Origin),
			MergedConstraint:   expl.MergedConstraint,
			Reason:             SelectionReason(expl.Reason),
			RejectedCandidates: rejected,
			ConstraintSources:  sources,
		}
	}
	return out
}
