package entity

import (
	"errors"
	"fmt"
	"strings"
)

// ComponentDependency is a version-specific dependency requirement: the
// component a version requires (optionally catalog-qualified), an optional
// version constraint reference and whether the dependency is optional.
// Declarations are pure metadata at this stage — constraints are references
// that are neither parsed nor evaluated here; that is the job of the resolver
// built on the dependency graph and the SemVer layer.
type ComponentDependency struct {
	// ID is the required component id; it may be catalog-qualified
	// ("catalogID:componentID") when it refers to a component of another
	// catalog.
	ID string `json:"id" yaml:"id"`
	// Constraint is an optional version constraint reference (e.g. ">=1.2.0",
	// "^2.0.0") using the syntax documented by the SemVer layer. An empty
	// constraint matches every version. It is metadata only: evaluation
	// happens during resolution, not at catalog load time.
	Constraint string `json:"constraint,omitempty" yaml:"constraint,omitempty"`
	// Optional marks the dependency as recommended but not required.
	Optional bool `json:"optional,omitempty" yaml:"optional,omitempty"`
}

// ComponentVersion is one supported version of a component as declared in the
// catalog. Version metadata is declarative: it carries dependencies, yanked
// state and human-readable notes, but no version-solving logic. A component
// that declares no versions implicitly exposes a single latest version.
type ComponentVersion struct {
	// Version is the logical version identifier as declared in the catalog
	// (e.g. "3.8.1.0", "2.5"). It is free-form and used for display,
	// constraint/semantics are handled by a later layer.
	Version string `json:"version" yaml:"version"`
	// Tag is the provider-specific release reference (e.g. a GitHub release
	// tag). When empty, the Version field is used as the tag for backwards
	// compatibility. This decouples the generic version model from one
	// provider's naming convention.
	Tag string `json:"tag,omitempty" yaml:"tag,omitempty"`
	// Name is an optional human-readable label for this version.
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
	// Dependencies lists the component ids this version requires, in
	// declaration order.
	Dependencies []ComponentDependency `json:"dependencies,omitempty" yaml:"dependencies,omitempty"`
	// Yanked marks the version as unavailable: it stays declared for
	// compatibility/metadata purposes but must not be installed.
	Yanked bool `json:"yanked,omitempty" yaml:"yanked,omitempty"`
	// YankedReason is an optional human-readable note explaining a yank.
	YankedReason string `json:"yanked_reason,omitempty" yaml:"yanked_reason,omitempty"`
	// Description is an optional human-readable description of the version.
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
}

// ComponentVersions is the ordered list of versions a component declares. A
// nil ComponentVersions keeps the legacy latest-only behavior.
type ComponentVersions []ComponentVersion

// Validate returns an actionable error when the version metadata is malformed:
// an empty but explicitly-present list, blank version ids, duplicate versions
// or malformed dependency declarations. It is called at catalog load time so a
// broken catalog fails fast. Dependency references are not resolved here — that
// is the job of the future resolver.
func (versions ComponentVersions) Validate() error {
	if versions == nil {
		return nil
	}
	if len(versions) == 0 {
		return errors.New("empty versions list; omit the field for a latest-only component or declare at least one version")
	}

	seen := make(map[string]bool, len(versions))
	for i, v := range versions {
		if strings.TrimSpace(v.Version) == "" {
			return fmt.Errorf("version #%d has an empty version id", i)
		}
		if seen[v.Version] {
			return fmt.Errorf("duplicate version id %q", v.Version)
		}
		seen[v.Version] = true

		deps := make(map[string]bool, len(v.Dependencies))
		for _, dep := range v.Dependencies {
			if strings.TrimSpace(dep.ID) == "" {
				return fmt.Errorf("version %q declares a dependency without an id", v.Version)
			}
			if deps[dep.ID] {
				return fmt.Errorf("version %q declares duplicate dependency %q", v.Version, dep.ID)
			}
			deps[dep.ID] = true
		}
	}
	return nil
}
