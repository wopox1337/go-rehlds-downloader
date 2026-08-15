package entity

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"
)

// ComponentKind represents classification of a component.
type ComponentKind string

// OS represents a target operating system.
type OS string

// Supported target operating systems.
const (
	OSLinux OS = "linux"
	OSWin32 OS = "win32"
)

// InstallMapping describes how files from an archive should be mapped into target filesystem.
type InstallMapping struct {
	From string `json:"from" yaml:"from"`
	To   string `json:"to" yaml:"to"`
	OS   string `json:"os,omitempty" yaml:"os,omitempty"`
}

// ConfigPatch describes a single patch operation to apply to a config file.
type ConfigPatch struct {
	File   string `json:"file" yaml:"file"`
	Action string `json:"action" yaml:"action"` // e.g. "append_unique", "replace_or_add"
	Key    string `json:"key,omitempty" yaml:"key,omitempty"`
	Value  string `json:"value" yaml:"value"`
	OS     string `json:"os,omitempty" yaml:"os,omitempty"`
}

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
	ID              string            `json:"id" yaml:"id"`
	Name            string            `json:"name" yaml:"name"`
	Sources         []ComponentSource `json:"sources" yaml:"sources"`
	Games           []string          `json:"games,omitempty" yaml:"games,omitempty"`
	Kind            ComponentKind     `json:"kind,omitempty" yaml:"kind,omitempty"`
	SupportedOS     []OS              `json:"supported_os,omitempty" yaml:"supported_os,omitempty"`
	SupportedGames  []string          `json:"supported_games,omitempty" yaml:"supported_games,omitempty"`
	DownloadPath    string            `json:"download_path,omitempty" yaml:"download_path,omitempty"`
	InstallMappings []InstallMapping  `json:"install_mappings,omitempty" yaml:"install_mappings,omitempty"`
	ConfigPatches   []ConfigPatch     `json:"config_patches,omitempty" yaml:"config_patches,omitempty"`
	InstallPlan     InstallPlan       `json:"install_plan,omitempty" yaml:"install_plan,omitempty"`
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

// BuildContext holds information about the target build/install environment used when applying
// install mappings and config patches.
type BuildContext struct {
	TargetGame string // e.g. "cstrike"
	TargetOS   OS     // "linux" | "win32"
	TargetDir  string // Root path of the target server (absolute or relative)
	GameDir    string // Resolved game directory under TargetDir, e.g. "cstrike"
}
