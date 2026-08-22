package entity

import (
	"errors"
	"fmt"
	"strings"
)

// ManifestSchemaVersion is the only manifest schema version this build
// understands. Bump it whenever the manifest schema changes incompatibly;
// loaders reject documents declaring any other version with an actionable
// error instead of guessing.
const ManifestSchemaVersion = 1

// Manifest is a user/project-owned declarative description of the desired
// environment: which game/platform to target, an optional reusable profile to
// include and optional explicit component requirements. It describes WHAT the
// user wants — never HOW it is produced. Artifact URLs, provider release tags,
// resolved versions, sources and install steps are deliberately not part of a
// manifest: those are catalog/provider internals derived during resolution and
// planning.
//
// A minimal manifest:
//
//	schema_version: 1
//	game: cstrike
//	platform: linux
//	components:
//	  - rehlds
//
// Precedence rules between profiles and explicit components:
//
//   - Explicit components are ADDED to the profile's requirements; both sets
//     contribute to the resolution.
//   - When the same component id appears in both, the explicit requirement
//     WINS: its version/constraint replaces the profile's contribution for
//     that component (the user's project file is more specific than the
//     shared stack definition).
//   - Within the explicit list each id must be unique; duplicate ids are a
//     validation error, not a merge.
type Manifest struct {
	// SchemaVersion pins the manifest format this document was written for.
	// It must equal ManifestSchemaVersion; anything else fails validation so
	// old tools never misread newer documents.
	SchemaVersion int `json:"schema_version" yaml:"schema_version"`
	// Game is the optional target game id (e.g. "cstrike"). It must resolve
	// against the effective catalog's games at resolution time; empty means
	// no game constraint (legacy behavior).
	Game string `json:"game,omitempty" yaml:"game,omitempty"`
	// Platform is the optional target platform. It reuses the existing OS
	// compatibility model ("linux" / "win32"); empty means every platform.
	Platform OS `json:"platform,omitempty" yaml:"platform,omitempty"`
	// Profile references one catalog-defined profile by id (e.g. "csdm").
	// The referenced profile contributes its component requirements; see the
	// precedence rules above. Empty selects no profile.
	Profile string `json:"profile,omitempty" yaml:"profile,omitempty"`
	// Components are the explicit component requirements, in declaration
	// order: ids plus optional exact version pins or constraint references,
	// sharing the exact semantics of profile requirements (and of explicit
	// "id@version" CLI selections). Ids must be unique within the list.
	Components []ComponentRequirement `json:"components,omitempty" yaml:"components,omitempty"`
}

// Validate returns an actionable error when the manifest document is
// malformed: unsupported schema version, unknown platform values, ambiguous
// or duplicate component requirements, or a document that selects neither a
// profile nor any component. Game ids and profile ids are NOT resolved here —
// they are validated against the effective catalog during resolution, so a
// manifest referencing a stale id fails with ErrUnknownGame/ErrUnknownProfile
// context rather than as a file-format problem.
func (m Manifest) Validate() error {
	if m.SchemaVersion == 0 {
		return fmt.Errorf("manifest is missing schema_version; add \"schema_version: %d\"", ManifestSchemaVersion)
	}
	if m.SchemaVersion != ManifestSchemaVersion {
		return fmt.Errorf("unsupported manifest schema_version %d; this build supports %d", m.SchemaVersion, ManifestSchemaVersion)
	}
	switch m.Platform {
	case "", OSLinux, OSWin32:
	default:
		return fmt.Errorf("unknown platform %q; supported platforms: %s, %s", m.Platform, OSLinux, OSWin32)
	}

	hasSelection := m.Profile != "" || len(m.Components) > 0
	if !hasSelection {
		return errors.New("manifest selects nothing; declare a profile and/or at least one component")
	}

	if strings.TrimSpace(m.Game) != m.Game {
		// Defensive only: game ids are resolved against the catalog later;
		// surrounding whitespace would silently miss every game.
		return fmt.Errorf("game id %q has leading/trailing whitespace", m.Game)
	}

	seen := make(map[string]bool, len(m.Components))
	for i, req := range m.Components {
		if err := req.Validate(); err != nil {
			return fmt.Errorf("component #%d: %w", i, err)
		}
		if seen[req.ID] {
			return fmt.Errorf("manifest declares duplicate component %q; ids must be unique in the components list", req.ID)
		}
		seen[req.ID] = true
	}
	return nil
}

// Target maps the manifest onto the existing compatibility model. An unset
// game yields a Target without a game constraint; an unset platform yields no
// platform constraint.
func (m Manifest) Target() Target {
	return Target{Game: Game{ID: strings.TrimSpace(m.Game)}, Platform: m.Platform}
}

// ExplicitRequirements converts the manifest's explicit component list into
// resolver requirements carrying a "manifest" provenance label. The profile
// reference is deliberately not consulted here — use EffectiveRequirements
// for the merged view.
func (m Manifest) ExplicitRequirements() []VersionRequirement {
	reqs := make([]VersionRequirement, 0, len(m.Components))
	for _, r := range m.Components {
		reqs = append(reqs, VersionRequirement{
			ID:         r.ID,
			Version:    r.Version,
			Constraint: r.Constraint,
			Source:     "manifest",
		})
	}
	return reqs
}

// EffectiveRequirements merges the referenced profile's requirements with the
// manifest's explicit ones according to the documented precedence rules:
// explicit requirements win per component id (replacing the profile entry in
// place), profile-only entries keep their declaration order and explicit-only
// entries are appended after them. lookup resolves the manifest's profile id;
// an unknown profile id fails with ErrUnknownProfile. The result is the single
// requirement input to the resolver — no second resolution path exists.
func (m Manifest) EffectiveRequirements(lookup func(id string) (Profile, bool)) ([]VersionRequirement, error) {
	explicit := m.ExplicitRequirements()
	if m.Profile == "" {
		return explicit, nil
	}
	p, ok := lookup(strings.TrimSpace(m.Profile))
	if !ok || p.ID == "" {
		return nil, fmt.Errorf("%w: %q", ErrUnknownProfile, m.Profile)
	}
	return MergeVersionRequirements(p.VersionRequirements(), explicit), nil
}

// MergeVersionRequirements merges two ordered requirement lists into one.
// Entries from override replace same-id entries of primary in place; primary
// keeps its order, remaining override-only entries keep their relative order
// at the end. Neither list may itself contain duplicate ids — callers validate
// that before merging (profiles and manifests reject duplicates at load time).
// Conflicting pins/constraints are NOT errors here: they surface as typed
// resolver errors during resolution.
func MergeVersionRequirements(primary, override []VersionRequirement) []VersionRequirement {
	if len(primary) == 0 {
		return append([]VersionRequirement(nil), override...)
	}
	if len(override) == 0 {
		return append([]VersionRequirement(nil), primary...)
	}
	overrideByID := make(map[string]VersionRequirement, len(override))
	for _, r := range override {
		overrideByID[r.ID] = r
	}
	merged := make([]VersionRequirement, 0, len(primary)+len(override))
	replaced := make(map[string]bool, len(override))
	for _, r := range primary {
		if o, ok := overrideByID[r.ID]; ok {
			merged = append(merged, o)
			replaced[r.ID] = true
			continue
		}
		merged = append(merged, r)
	}
	for _, o := range override {
		if !replaced[o.ID] {
			merged = append(merged, o)
		}
	}
	return merged
}
