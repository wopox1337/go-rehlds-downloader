package entity

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"
)

// ComponentKind represents classification of a component.
type ComponentKind string

// ComponentServerBase is a whole game-server tree rather than an add-on.
const ComponentServerBase ComponentKind = "server_base"

// IsServerBase reports whether the component must be installed before add-ons.
func (c Component) IsServerBase() bool { return c.Kind == ComponentServerBase }

// OS represents a target operating system.
type OS string

// Supported target operating systems.
const (
	OSLinux OS = "linux"
	OSWin32 OS = "win32"
)

// SourceKind identifies the provider that resolves a component source (e.g.
// "github" for GitHub Releases or "http" for direct archive downloads). Kinds
// are open-ended strings: adding a new provider must not require changes to
// domain or usecase code.
type SourceKind string

// ComponentSource describes one downloadable archive of a component. A single
// component can expose multiple sources (e.g. one per OS and/or gamemod) that
// are downloaded and installed in catalog order.
type ComponentSource struct {
	// Kind selects the provider responsible for resolving this source. An
	// empty kind means "auto-detect" (URL classification in infrastructure).
	Kind         SourceKind `json:"kind,omitempty" yaml:"kind,omitempty"`
	URL          string     `json:"url" yaml:"url"`
	OS           OS         `json:"os,omitempty" yaml:"os,omitempty"`
	Variant      string     `json:"variant,omitempty" yaml:"variant,omitempty"`
	AssetPattern string     `json:"asset_pattern,omitempty" yaml:"asset_pattern,omitempty"`
	// BuildSeries selects the highest GitHub tag of the form <series>.<build>.
	// Its asset pattern must contain a single * for the build number.
	BuildSeries string `json:"build_series,omitempty" yaml:"build_series,omitempty"`
	SHA256      string `json:"sha256,omitempty" yaml:"sha256,omitempty"`
}

// Label returns a short human-readable identifier for the source (e.g. "linux"
// or "linux:custom") used in progress reporting and UI rows.
func (s ComponentSource) Label() string {
	var parts []string
	if s.OS != "" {
		parts = append(parts, string(s.OS))
	}
	if s.Variant != "" {
		parts = append(parts, s.Variant)
	}
	return strings.Join(parts, ":")
}

// SourceKeyFor returns a stable key identifying a component source pair (used
// for progress reporting and UI rows). Single-source components yield the
// plain component ID.
func SourceKeyFor(componentID string, src ComponentSource) string {
	label := src.Label()
	if label == "" {
		return componentID
	}
	return componentID + ":" + label
}

// RenderAssetPattern fills the OS template variable ({{ .OS }}) of the
// source's asset_pattern. The source's own OS wins when set; otherwise the
// run's target OS is used. Returns an empty string when no pattern is set.
func (s ComponentSource) RenderAssetPattern(targetOS OS) (string, error) {
	if s.AssetPattern == "" {
		return "", nil
	}
	osName := targetOS
	if s.OS != "" {
		osName = s.OS
	}
	tmpl, err := template.New("asset_pattern").Parse(s.AssetPattern)
	if err != nil {
		return "", fmt.Errorf("parse asset pattern %q: %w", s.AssetPattern, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, struct{ OS string }{OS: string(osName)}); err != nil {
		return "", fmt.Errorf("execute asset pattern %q: %w", s.AssetPattern, err)
	}
	return buf.String(), nil
}

// Component describes a downloadable ReHLDS ecosystem package.
type Component struct {
	ID             string            `json:"id" yaml:"id"`
	Name           string            `json:"name" yaml:"name"`
	Sources        []ComponentSource `json:"sources" yaml:"sources"`
	Games          []string          `json:"games,omitempty" yaml:"games,omitempty"`
	Kind           ComponentKind     `json:"kind,omitempty" yaml:"kind,omitempty"`
	SupportedOS    []OS              `json:"supported_os,omitempty" yaml:"supported_os,omitempty"`
	SupportedGames []string          `json:"supported_games,omitempty" yaml:"supported_games,omitempty"`
	InstallPlan    InstallPlan       `json:"install_plan,omitempty" yaml:"install_plan,omitempty"`
	// Dependencies apply to every version, including unversioned direct archives.
	Dependencies []ComponentDependency `json:"dependencies,omitempty" yaml:"dependencies,omitempty"`
	// Versions are the version-specific metadata this component declares, in
	// declaration order. A nil Versions keeps the legacy latest-only behavior:
	// the component resolves its latest release and carries no version
	// metadata. Version metadata is declarative only; no constraint evaluation
	// or resolution happens at catalog load time.
	Versions ComponentVersions `json:"versions,omitempty" yaml:"versions,omitempty"`
	// CatalogID is the namespace of the catalog that contributed this
	// component (empty for the primary catalog). It is set during catalog
	// composition; a non-empty CatalogID means ID carries the qualified
	// "catalogID:componentID" form.
	CatalogID string `json:"catalog_id,omitempty" yaml:"catalog_id,omitempty"`
}

// DependenciesFor returns component-wide and version-specific requirements
// in declaration order. It also works for latest-only sources (no version).
func (c Component) DependenciesFor(version string) []ComponentDependency {
	for _, v := range c.Versions {
		if v.Version == version && len(v.Dependencies) != 0 {
			return append(append([]ComponentDependency(nil), c.Dependencies...), v.Dependencies...)
		}
	}
	return c.Dependencies
}

// QualifiedID returns the catalog-qualified component ID ("catalogID:componentID")
// or the bare ID when the component belongs to no (or the primary) catalog. It
// is idempotent: an already-qualified ID is returned unchanged.
func (c Component) QualifiedID() string {
	if c.CatalogID == "" {
		return c.ID
	}
	prefix := c.CatalogID + ":"
	if strings.HasPrefix(c.ID, prefix) {
		return c.ID
	}
	return prefix + c.ID
}

// ActiveSources returns the sources applicable to the given target OS, in
// catalog order. A component must declare its download sources explicitly via
// Sources; an empty targetOS includes sources of every OS.
func (c Component) ActiveSources(targetOS OS) []ComponentSource {
	if len(c.Sources) == 0 {
		return nil
	}
	out := make([]ComponentSource, 0, len(c.Sources))
	for _, s := range c.Sources {
		if s.OS == "" || targetOS == "" || s.OS == targetOS {
			out = append(out, s)
		}
	}
	return out
}

// ActiveSourcesForTarget excludes the built-in Counter-Strike AMX Mod X
// extension when building another game's server. Base AMX Mod X still applies
// where the catalog supports it. An unspecified game keeps the original set.
func (c Component) ActiveSourcesForTarget(target Target) []ComponentSource {
	sources := c.ActiveSources(target.Platform)
	if c.ID != "amxmodx" || !target.HasGame() || target.Game.ID == "cstrike" {
		return sources
	}
	out := sources[:0]
	for _, src := range sources {
		if src.Variant != "cstrike" {
			out = append(out, src)
		}
	}
	return out
}

// EffectiveOS returns the OS downloads should target: currentOS when it is
// among SupportedOS, otherwise the first supported OS (falling back to
// currentOS).
func (c Component) EffectiveOS(currentOS OS) OS {
	if len(c.SupportedOS) == 0 {
		return currentOS
	}
	for _, os := range c.SupportedOS {
		if os == currentOS {
			return currentOS
		}
	}
	return c.SupportedOS[0]
}

// CompatibleWithGame reports whether the component supports the given game. A
// component with an empty games declaration is compatible with every game.
func (c Component) CompatibleWithGame(gameID string) bool {
	if gameID == "" || len(c.Games) == 0 {
		return true
	}
	for _, g := range c.Games {
		if g == gameID {
			return true
		}
	}
	return false
}

// CompatibleWithPlatform reports whether the component supports the given
// platform (OS). A component with an empty supported_os declaration is
// compatible with every platform.
func (c Component) CompatibleWithPlatform(os OS) bool {
	if os == "" || len(c.SupportedOS) == 0 {
		return true
	}
	for _, s := range c.SupportedOS {
		if s == os {
			return true
		}
	}
	return false
}

// CompatibleWithTarget reports whether the component can be installed for the
// target game/platform. Compatibility is evaluated before resolution so
// incompatible components can be excluded or disabled ahead of selection.
func (c Component) CompatibleWithTarget(t Target) bool {
	return c.CompatibleWithGame(t.Game.ID) && c.CompatibleWithPlatform(t.Platform)
}

// IncompatibleReason returns a short human-readable reason why the component
// cannot be installed for the target, or an empty string when it is
// compatible. Game ids are looked up in gameNames (id → display name) and fall
// back to the raw id. Examples: "Counter-Strike 1.6 only", "linux only",
// "Counter-Strike 1.6, linux only".
func (c Component) IncompatibleReason(t Target, gameNames map[string]string) string {
	if c.CompatibleWithTarget(t) {
		return ""
	}
	var parts []string
	if !c.CompatibleWithGame(t.Game.ID) {
		names := make([]string, 0, len(c.Games))
		for _, id := range c.Games {
			if name, ok := gameNames[id]; ok {
				names = append(names, name)
			} else {
				names = append(names, id)
			}
		}
		parts = append(parts, strings.Join(names, ", ")+" only")
	}
	if !c.CompatibleWithPlatform(t.Platform) {
		parts = append(parts, string(t.Platform)+" only")
	}
	return strings.Join(parts, ", ")
}

// ResolveReleaseTag returns the provider-specific release tag for the given
// catalog version id. When the version declares an explicit Tag, it is
// returned. An empty Tag means the provider-specific reference is missing —
// the caller must handle this at the provider boundary. An empty versionID
// returns "" (meaning "resolve latest"). An unknown versionID also returns ""
// so callers can detect the mismatch.
func (c Component) ResolveReleaseTag(versionID string) string {
	if versionID == "" {
		return ""
	}
	for _, v := range c.Versions {
		if v.Version == versionID {
			return v.Tag
		}
	}
	return ""
}

// BuildContext holds information about the target build/install environment used when applying
// a component's declarative install_plan.
type BuildContext struct {
	TargetGame string // e.g. "cstrike"
	TargetOS   OS     // "linux" | "win32"
	TargetDir  string // Root path of the target server (absolute or relative)
	GameDir    string // Resolved game directory under TargetDir, e.g. "cstrike"
}
