package entity

// Artifact is a single concrete file selected for download from a component
// source. It decouples release discovery (entity.Release / entity.Asset) from
// the download and install phases: a Release exposes many candidate assets, an
// Artifact is the exact choice a plan will fetch and install.
type Artifact struct {
	// LocalOnly forbids network access when API metadata is past its freshness TTL.
	LocalOnly bool
	// FallbackCause retains the typed, transient API failure for local-only plans.
	FallbackCause error `json:"-"`
	// Source is the component source the artifact was selected from. It is
	// kept on the artifact so a plan is self-contained for the install phase
	// (build-context OS, progress keys, config patching).
	Source ComponentSource
	// Name is the asset file name, used as the download destination file.
	Name string
	// URL is the direct download location of the asset.
	URL string
	// Size is the asset size in bytes.
	Size int64
	// Digest is the expected upstream digest, if supplied.
	Digest string
	// Version is the resolved release tag, e.g. "3.8.1.0".
	Version string
	// OS is the OS the artifact targets: the source's own OS wins over the
	// run's target OS.
	OS OS
}

// SourceID returns the stable progress/UI key for the artifact's source,
// computed against the owning component ID.
func (a Artifact) SourceID(componentID string) string {
	return SourceKeyFor(componentID, a.Source)
}

// DownloadPlan is an immutable description of everything a run will download
// and install, produced before any filesystem mutation. Order is significant:
// install executes serially in exactly this order.
type DownloadPlan struct {
	Components []ComponentPlan
}

// ComponentPlan groups the artifacts of a single component, in catalog source
// order. Failures records the sources that could not produce an artifact so a
// partial plan still reports per-source status instead of dropping them.
type ComponentPlan struct {
	Component Component
	// Version is the resolved catalog version id selected for the component
	// ("" in the legacy latest-only path that resolves no versions).
	Version   string
	Artifacts []Artifact
	Failures  []SourceFailure
	// Err is a component-level resolution failure (e.g. no active sources);
	// it prevents any artifact of the component from being produced.
	Err error
}

// SourceFailure describes a source whose release/asset could not be resolved.
type SourceFailure struct {
	Source ComponentSource
	Err    error
}
