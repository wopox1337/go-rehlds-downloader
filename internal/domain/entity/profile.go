package entity

import (
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// ComponentRequirement is one component requirement of a profile: the required
// component id (bare or catalog-qualified) plus an optional exact version pin
// or version constraint reference. Requirements are declarative desired state:
// they never duplicate component definitions and are neither resolved nor
// evaluated at load time — that is the job of the resolver layer built on top.
type ComponentRequirement struct {
	// ID is the effective component id to include (e.g. "rehlds" or
	// "csdm:csdm_mod").
	ID string `json:"id" yaml:"id"`
	// Version pins the exact catalog version id (same semantics as an
	// explicit request pin). Empty lets the selection policy choose.
	Version string `json:"version,omitempty" yaml:"version,omitempty"`
	// Constraint is an optional version constraint reference (e.g. "^2.0.0")
	// using the syntax documented by the SemVer layer. An empty constraint
	// matches every version. It is metadata only: evaluation happens during
	// resolution, not at load time.
	Constraint string `json:"constraint,omitempty" yaml:"constraint,omitempty"`
}

// Validate returns an actionable error when the requirement is malformed: an
// empty component id or an ambiguous entry declaring both an exact version and
// a constraint. Constraint syntax is deliberately not checked here — that is
// the resolver's job.
func (r ComponentRequirement) Validate() error {
	id := strings.TrimSpace(r.ID)
	if id == "" {
		return errors.New("requirement has an empty component id")
	}
	if strings.Contains(id, "@") {
		return fmt.Errorf("requirement id %q must not contain \"@\"; use the \"id@version\" scalar form or the version field", r.ID)
	}
	if r.Version != "" && r.Constraint != "" {
		return fmt.Errorf("component %q declares both an exact version %q and a constraint %q; use version for a pin or constraint for a range, not both", r.ID, r.Version, r.Constraint)
	}
	return nil
}

// UnmarshalYAML decodes all accepted YAML shapes of a component requirement:
// a plain scalar names the component ("- rehlds") with the same `id@version`
// pin convention as CLI --component entries ("- regamedll@5.26.2.712"), a
// mapping carries the id plus an optional exact version or constraint
// reference.
func (r *ComponentRequirement) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		id, version, err := parseRequirementScalar(value.Value)
		if err != nil {
			return err
		}
		r.ID, r.Version = id, version
		return nil
	}
	type raw ComponentRequirement
	var out raw
	if err := value.Decode(&out); err != nil {
		return err
	}
	*r = ComponentRequirement(out)
	return nil
}

// parseRequirementScalar splits an "id@version" requirement scalar into its
// parts. The separator is the last "@" so ids may not contain it, while
// versions keep their full form.
func parseRequirementScalar(raw string) (string, string, error) {
	s := strings.TrimSpace(raw)
	at := strings.LastIndex(s, "@")
	if at < 0 {
		return s, "", nil
	}
	id := strings.TrimSpace(s[:at])
	version := strings.TrimSpace(s[at+1:])
	if id == "" || version == "" {
		return "", "", fmt.Errorf("invalid component requirement %q: expected \"id\" or \"id@version\"", raw)
	}
	return id, version, nil
}

// Profile is a reusable, catalog-defined desired stack: a named list of
// component requirements users can select instead of enumerating components by
// hand. A profile composes selections and constraints without duplicating
// component definitions; it carries no sources, install steps or provider
// details — those remain owned by the referenced components.
type Profile struct {
	// ID is the canonical profile id (e.g. "minimal", "full", "csdm") used in
	// catalogs, the CLI and the application API.
	ID string `json:"id" yaml:"id"`
	// Name is the human-readable display name shown in listings/UI.
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
	// Description explains what the stack is for (user-facing discovery).
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	// Requirements are the component requirements of the stack, in
	// declaration order. Declaration order is preserved because it doubles as
	// the presentation order for discovery UIs; installation order is derived
	// from dependency resolution, not from this list.
	Requirements []ComponentRequirement `json:"components" yaml:"components"`
}

// DisplayName returns the human-readable profile name, falling back to the id.
func (p Profile) DisplayName() string {
	if p.Name != "" {
		return p.Name
	}
	return p.ID
}

// VersionRequirements converts the profile's declarative requirements into
// resolver requirements. Each entry carries a "profile:<id>" provenance label
// so resolution diagnostics can tell profile-sourced constraints apart from
// explicit ones. The conversion is pure: it resolves and evaluates nothing.
func (p Profile) VersionRequirements() []VersionRequirement {
	reqs := make([]VersionRequirement, 0, len(p.Requirements))
	for _, r := range p.Requirements {
		reqs = append(reqs, VersionRequirement{
			ID:         r.ID,
			Version:    r.Version,
			Constraint: r.Constraint,
			Source:     "profile:" + p.ID,
		})
	}
	return reqs
}

// Validate returns an actionable error when the profile is malformed: an empty
// id, no component requirements at all, or invalid/duplicate requirements.
// Component references are not resolved here — unknown ids surface during
// resolution so stale profiles fail against the composed catalog, not the file.
func (p Profile) Validate() error {
	if strings.TrimSpace(p.ID) == "" {
		return errors.New("profile without an id")
	}
	if len(p.Requirements) == 0 {
		return fmt.Errorf("profile %q has no component requirements; declare at least one component", p.ID)
	}
	seen := make(map[string]bool, len(p.Requirements))
	for i, req := range p.Requirements {
		if err := req.Validate(); err != nil {
			return fmt.Errorf("profile %q requirement #%d: %w", p.ID, i, err)
		}
		if seen[req.ID] {
			return fmt.Errorf("profile %q declares duplicate component requirement %q", p.ID, req.ID)
		}
		seen[req.ID] = true
	}
	return nil
}

// Profiles is the ordered list of profiles declared by one catalog document.
// A nil Profiles means the catalog declares none.
type Profiles []Profile

// Validate returns an actionable error when any profile in the list is
// malformed or when profile ids collide within the list. It is called at
// catalog load time so a broken catalog fails fast.
func (profiles Profiles) Validate() error {
	seen := make(map[string]bool, len(profiles))
	for _, p := range profiles {
		if err := p.Validate(); err != nil {
			return err
		}
		if seen[p.ID] {
			return fmt.Errorf("duplicate profile id %q", p.ID)
		}
		seen[p.ID] = true
	}
	return nil
}
