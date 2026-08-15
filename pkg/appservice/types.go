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
	// CatalogID is the namespace of the catalog that contributed this
	// component (empty for the primary catalog).
	CatalogID string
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

// PlanRequest requests the resolved download/install plan for the component
// IDs given, filtered by TargetOS ("linux", "win32" or empty for every OS).
type PlanRequest struct {
	ComponentIDs []string
	TargetOS     string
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
// given. PreserveArchives keeps downloaded archives after installation;
// OutputPath overrides the runtime staging root (archives are saved there and
// installed files are materialized under its dist/ subdirectory). Empty
// OutputPath selects the service's default output directory.
type InstallRequest struct {
	ComponentIDs     []string
	TargetOS         string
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
