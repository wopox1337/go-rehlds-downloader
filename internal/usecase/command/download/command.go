package download

import (
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// DefaultOutputDir is the runtime-owned default staging root: downloaded
// archives are saved there and installed files are materialized under its
// dist/ subdirectory. It is application configuration, not component metadata.
const DefaultOutputDir = "./rehlds_output"

// Command triggers parallel download of selected components.
type Command struct {
	Components []entity.Component
	// Requirements are optional explicit component version requirements
	// (ids plus optional version pins). When set, the plan resolves the
	// dependency graph first: the component set and the install order follow
	// the deterministic resolution order (dependencies before dependents) and
	// a resolution failure aborts the run before any download. An empty value
	// keeps the legacy latest-only component-list behavior.
	Requirements []entity.VersionRequirement
	TargetOS     entity.OS
	// TargetGame is the target game of the run. Its GameDir drives the
	// {{ .GameDir }} install template variable; an empty value falls back to
	// the per-component games declaration (legacy behavior).
	TargetGame       entity.Game
	ModularBase      bool
	Reporter         port.ProgressReporter
	PreserveArchives bool
	// OutputDir is the runtime-owned staging root (archives are saved here and
	// installed files are materialized under its dist/ subdirectory). Empty
	// selects download.DefaultOutputDir.
	OutputDir string
}

// Result holds the outcome of a component download: one ArchiveResult per
// source (a component may expose multiple archives, e.g. per OS or variant).
// Err is non-nil when at least one archive failed, so a partially successful
// run can still report per-component status instead of dropping everything.
type Result struct {
	Component entity.Component
	Archives  []ArchiveResult
	Err       error
}

// ArchiveResult holds the outcome of a single source download. Artifact is the
// concrete file this archive resolves to (the release metadata it was selected
// from is not carried forward beyond the plan).
type ArchiveResult struct {
	// Reused denotes a reverified private AMX Mod X cache copy.
	Reused    bool
	Source    entity.ComponentSource
	Artifact  entity.Artifact
	SavedPath string
	Err       error
}
