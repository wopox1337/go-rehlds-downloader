package config

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"gopkg.in/yaml.v3"
)

//go:embed components.yaml
var componentsYAML []byte

const externalCatalogFilename = "components.yaml"

// catalogIDPattern validates catalog namespaces used to qualify component IDs.
var catalogIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

type catalog struct {
	components  []entity.Component
	games       []entity.Game
	byID        map[string]entity.Component
	catalogs    []entity.Catalog
	profiles    []entity.Profile
	profileByID map[string]entity.Profile
}

// catalogMeta is the optional top-level catalog metadata block.
type catalogMeta struct {
	ID          string `json:"id,omitempty" yaml:"id,omitempty"`
	Name        string `json:"name,omitempty" yaml:"name,omitempty"`
	Version     string `json:"version,omitempty" yaml:"version,omitempty"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
}

type componentsFile struct {
	Catalog    catalogMeta      `json:"catalog,omitempty" yaml:"catalog,omitempty"`
	Games      []gameEntry      `json:"games,omitempty" yaml:"games,omitempty"`
	Components []componentEntry `json:"components" yaml:"components"`
	Profiles   []profileEntry   `json:"profiles,omitempty" yaml:"profiles,omitempty"`
}

// gameEntry is the catalog-level games registry entry: declarative metadata
// that gives the catalog's components a known set of target games.
type gameEntry struct {
	ID   string `json:"id" yaml:"id"`
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
	Dir  string `json:"dir,omitempty" yaml:"dir,omitempty"`
}

type sourceEntry struct {
	Kind         string `json:"kind,omitempty" yaml:"kind,omitempty"`
	URL          string `json:"url" yaml:"url"`
	OS           string `json:"os,omitempty" yaml:"os,omitempty"`
	Variant      string `json:"variant,omitempty" yaml:"variant,omitempty"`
	AssetPattern string `json:"asset_pattern,omitempty" yaml:"asset_pattern,omitempty"`
	BuildSeries  string `json:"build_series,omitempty" yaml:"build_series,omitempty"`
	SHA256       string `json:"sha256,omitempty" yaml:"sha256,omitempty"`
}

type componentEntry struct {
	ID             string             `json:"id" yaml:"id"`
	Name           string             `json:"name" yaml:"name"`
	Sources        []sourceEntry      `json:"sources" yaml:"sources"`
	Games          []string           `json:"games,omitempty" yaml:"games,omitempty"`
	Kind           string             `json:"kind,omitempty" yaml:"kind,omitempty"`
	SupportedOS    []string           `json:"supported_os,omitempty" yaml:"supported_os,omitempty"`
	SupportedGames []string           `json:"supported_games,omitempty" yaml:"supported_games,omitempty"`
	InstallPlan    entity.InstallPlan `json:"install_plan,omitempty" yaml:"install_plan,omitempty"`
	Dependencies   []dependencyEntry  `json:"dependencies,omitempty" yaml:"dependencies,omitempty"`
	Versions       []versionEntry     `json:"versions,omitempty" yaml:"versions,omitempty"`
}

// versionEntry is the catalog-level representation of one component version.
type versionEntry struct {
	Version      string            `json:"version" yaml:"version"`
	Tag          string            `json:"tag,omitempty" yaml:"tag,omitempty"`
	Name         string            `json:"name,omitempty" yaml:"name,omitempty"`
	Dependencies []dependencyEntry `json:"dependencies,omitempty" yaml:"dependencies,omitempty"`
	Yanked       bool              `json:"yanked,omitempty" yaml:"yanked,omitempty"`
	YankedReason string            `json:"yanked_reason,omitempty" yaml:"yanked_reason,omitempty"`
	Description  string            `json:"description,omitempty" yaml:"description,omitempty"`
}

// dependencyEntry declares one version-specific dependency of a component.
type dependencyEntry struct {
	ID         string `json:"id" yaml:"id"`
	Constraint string `json:"constraint,omitempty" yaml:"constraint,omitempty"`
	Optional   bool   `json:"optional,omitempty" yaml:"optional,omitempty"`
}

// profileEntry is the catalog-level representation of one reusable profile.
// Component requirements decode through entity.ComponentRequirement, which
// accepts both the scalar shorthand ("- rehlds") and the explicit mapping
// form ("- id: rehlds\n  constraint: ^2.0.0").
type profileEntry struct {
	ID          string                        `json:"id" yaml:"id"`
	Name        string                        `json:"name,omitempty" yaml:"name,omitempty"`
	Description string                        `json:"description,omitempty" yaml:"description,omitempty"`
	Components  []entity.ComponentRequirement `json:"components" yaml:"components"`
}

// NewCatalog loads the default component catalog (external components.yaml
// next to the executable when present, otherwise the embedded one) and wraps
// it as the primary catalog with bare component IDs. Callers that want to
// compose multiple local/remote catalogs should use LoadCatalogs instead.
func NewCatalog() (port.ComponentCatalog, error) {
	return LoadCatalogs(nil, 0, false)
}

// ExportEmbeddedCatalog writes the catalog built into the binary next to the
// executable. It never overwrites an existing user-managed configuration.
func ExportEmbeddedCatalog() (string, error) {
	path, err := externalCatalogPath()
	if err != nil {
		return "", fmt.Errorf("resolve external components config path: %w", err)
	}
	if err := exportEmbeddedCatalogTo(path); err != nil {
		return "", err
	}
	return path, nil
}

func externalCatalogPath() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(executable), externalCatalogFilename), nil
}

func exportEmbeddedCatalogTo(path string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("components config %q already exists; refusing to overwrite it", path)
		}
		return fmt.Errorf("create components config %q: %w", path, err)
	}
	defer file.Close()

	if _, err := file.Write(componentsYAML); err != nil {
		return fmt.Errorf("write components config %q: %w", path, err)
	}
	return nil
}

// defaultCatalog loads the effective default catalog: the user-managed
// components.yaml next to the executable when it exists, otherwise the catalog
// embedded in the binary. The default catalog always acts as the primary
// catalog (bare component IDs).
func defaultCatalog() (entity.Catalog, error) {
	path, err := externalCatalogPath()
	if err != nil {
		return entity.Catalog{}, fmt.Errorf("resolve external components config path: %w", err)
	}

	contents, err := os.ReadFile(path)
	if err == nil {
		slog.Info("loading external component catalog", "path", path)
		return parseCatalog(contents, path, entity.CatalogSourceLocal)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return entity.Catalog{}, fmt.Errorf("read external components config %q: %w", path, err)
	}

	slog.Debug("loading embedded component catalog")
	return parseCatalog(componentsYAML, "", entity.CatalogSourceEmbedded)
}

// newCatalog parses a single catalog document and wraps it as the effective
// (primary, bare-ID) catalog. It is used by tests and single-catalog callers.
func newCatalog(contents []byte) (port.ComponentCatalog, error) {
	cat, err := parseCatalog(contents, "", entity.CatalogSourceEmbedded)
	if err != nil {
		return nil, err
	}
	return wrapComposed([]entity.Catalog{cat})
}

// wrapComposed builds the effective catalog from the given source catalogs,
// applying the deterministic composition rules (see entity.ComposeCatalogs and
// entity.ComposeProfiles).
func wrapComposed(catalogs []entity.Catalog) (port.ComponentCatalog, error) {
	components, err := entity.ComposeCatalogs(catalogs)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]entity.Component, len(components))
	for _, c := range components {
		byID[c.ID] = c
	}

	profiles, err := entity.ComposeProfiles(catalogs)
	if err != nil {
		return nil, err
	}
	profileByID := make(map[string]entity.Profile, len(profiles))
	for _, p := range profiles {
		profileByID[p.ID] = p
	}

	return &catalog{
		components:  components,
		games:       entity.ComposeGames(catalogs, components),
		byID:        byID,
		catalogs:    catalogs,
		profiles:    profiles,
		profileByID: profileByID,
	}, nil
}

// parseCatalog parses and validates one catalog document. Every schema or
// declarative validation error is wrapped with entity.ErrInvalidCatalog so
// callers can distinguish a bad catalog from a network/IO failure.
func parseCatalog(contents []byte, source string, kind entity.CatalogSourceKind) (entity.Catalog, error) {
	var file componentsFile
	if err := yaml.Unmarshal(contents, &file); err != nil {
		return entity.Catalog{}, fmt.Errorf("%w: parse catalog %q: %v", entity.ErrInvalidCatalog, source, err)
	}

	if file.Catalog.ID != "" && !catalogIDPattern.MatchString(file.Catalog.ID) {
		return entity.Catalog{}, fmt.Errorf("%w: catalog %q declares invalid id %q (use lowercase letters, digits, '_' or '-')", entity.ErrInvalidCatalog, source, file.Catalog.ID)
	}

	games, err := parseGames(file.Games, source)
	if err != nil {
		return entity.Catalog{}, err
	}
	knownGames := make(map[string]bool, len(games))
	for _, g := range games {
		knownGames[g.ID] = true
	}

	components := make([]entity.Component, 0, len(file.Components))
	seen := make(map[string]bool, len(file.Components))

	for _, entry := range file.Components {
		if _, dup := seen[entry.ID]; dup {
			return entity.Catalog{}, fmt.Errorf("%w: catalog %q defines duplicate component id %q", entity.ErrInvalidCatalog, source, entry.ID)
		}
		seen[entry.ID] = true

		// A games registry makes the catalog's compatibility contract
		// explicit: every component game reference must resolve to a declared
		// game, otherwise the component would never be offered for any target.
		for _, g := range entry.Games {
			if len(games) > 0 && !knownGames[g] {
				return entity.Catalog{}, fmt.Errorf("%w: component %q references game %q which is not declared in the catalog's games block", entity.ErrInvalidCatalog, entry.ID, g)
			}
		}

		c := entity.Component{
			ID:             entry.ID,
			Name:           entry.Name,
			Games:          entry.Games,
			Kind:           entity.ComponentKind(entry.Kind),
			SupportedGames: entry.SupportedGames,
		}

		// fill SupportedOS as typed slice
		if len(entry.SupportedOS) > 0 {
			so := make([]entity.OS, 0, len(entry.SupportedOS))
			for _, s := range entry.SupportedOS {
				so = append(so, entity.OS(s))
			}
			c.SupportedOS = so
		}

		// validate the declarative install plan; a broken plan fails the whole
		// catalog load with an actionable message instead of silently no-oping
		if err := entry.InstallPlan.Validate(); err != nil {
			return entity.Catalog{}, fmt.Errorf("%w: component %q: invalid install_plan: %v", entity.ErrInvalidCatalog, entry.ID, err)
		}
		c.InstallPlan = entry.InstallPlan

		seenDeps := make(map[string]bool, len(entry.Dependencies))
		for _, d := range entry.Dependencies {
			if strings.TrimSpace(d.ID) == "" || seenDeps[d.ID] {
				return entity.Catalog{}, fmt.Errorf("%w: component %q: empty or duplicate dependency %q", entity.ErrInvalidCatalog, entry.ID, d.ID)
			}
			seenDeps[d.ID] = true
			c.Dependencies = append(c.Dependencies, entity.ComponentDependency{ID: d.ID, Constraint: d.Constraint, Optional: d.Optional})
		}

		// map versionEntry -> entity.ComponentVersion; nil means the component
		// keeps the legacy latest-only behavior, an explicit (even empty) list
		// is validated and must carry at least one version.
		if entry.Versions != nil {
			versions := make(entity.ComponentVersions, 0, len(entry.Versions))
			for _, v := range entry.Versions {
				deps := make([]entity.ComponentDependency, 0, len(v.Dependencies))
				for _, d := range v.Dependencies {
					deps = append(deps, entity.ComponentDependency{ID: d.ID, Constraint: d.Constraint, Optional: d.Optional})
				}
				versions = append(versions, entity.ComponentVersion{
					Version:      v.Version,
					Tag:          v.Tag,
					Name:         v.Name,
					Dependencies: deps,
					Yanked:       v.Yanked,
					YankedReason: v.YankedReason,
					Description:  v.Description,
				})
			}
			if err := versions.Validate(); err != nil {
				return entity.Catalog{}, fmt.Errorf("%w: component %q: invalid versions: %v", entity.ErrInvalidCatalog, entry.ID, err)
			}
			c.Versions = versions
		}

		// populate Sources — map sourceEntry -> entity.ComponentSource
		if len(entry.Sources) > 0 {
			sources := make([]entity.ComponentSource, 0, len(entry.Sources))
			for _, s := range entry.Sources {
				if s.BuildSeries != "" && (s.Kind != "github" || strings.Count(s.AssetPattern, "*") != 1) {
					return entity.Catalog{}, fmt.Errorf("%w: component %q: build_series requires a GitHub source and one build wildcard in asset_pattern", entity.ErrInvalidCatalog, entry.ID)
				}
				if s.SHA256 != "" {
					decoded, err := hex.DecodeString(s.SHA256)
					if s.Kind != "http" || err != nil || len(decoded) != sha256.Size {
						return entity.Catalog{}, fmt.Errorf("%w: component %q: sha256 must be a 64-digit hexadecimal pin on an http source", entity.ErrInvalidCatalog, entry.ID)
					}
				}
				sources = append(sources, entity.ComponentSource{
					Kind:         entity.SourceKind(s.Kind),
					URL:          s.URL,
					OS:           entity.OS(s.OS),
					Variant:      s.Variant,
					AssetPattern: s.AssetPattern,
					BuildSeries:  s.BuildSeries,
					SHA256:       s.SHA256,
				})
			}
			c.Sources = sources
		}

		components = append(components, c)
	}

	slog.Debug("catalog document parsed", "source", source, "kind", kind, "count", len(components))

	profiles, err := parseProfiles(file.Profiles, source)
	if err != nil {
		return entity.Catalog{}, err
	}

	return entity.Catalog{
		ID:          file.Catalog.ID,
		Name:        file.Catalog.Name,
		Version:     file.Catalog.Version,
		Description: file.Catalog.Description,
		Source:      source,
		SourceKind:  kind,
		Games:       games,
		Components:  components,
		Profiles:    profiles,
	}, nil
}

// parseGames parses and validates a catalog-level games registry. Duplicate
// or empty game ids are rejected with entity.ErrInvalidCatalog.
func parseGames(entries []gameEntry, source string) ([]entity.Game, error) {
	out := make([]entity.Game, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		if strings.TrimSpace(e.ID) == "" {
			return nil, fmt.Errorf("%w: catalog %q contains a game without an id", entity.ErrInvalidCatalog, source)
		}
		if seen[e.ID] {
			return nil, fmt.Errorf("%w: catalog %q defines duplicate game id %q", entity.ErrInvalidCatalog, source, e.ID)
		}
		seen[e.ID] = true
		out = append(out, entity.Game{ID: e.ID, Name: e.Name, Dir: e.Dir})
	}
	return out, nil
}

// parseProfiles parses and validates a catalog-level profiles block. Profile
// ids follow the catalog namespace charset, must be unique per document and
// every profile must declare at least one component requirement. Component
// references are not resolved here — unknown ids surface during resolution.
// Every schema or declarative error is wrapped with entity.ErrInvalidCatalog.
func parseProfiles(entries []profileEntry, source string) ([]entity.Profile, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	out := make(entity.Profiles, 0, len(entries))
	for _, e := range entries {
		switch {
		case strings.TrimSpace(e.ID) == "":
			return nil, fmt.Errorf("%w: catalog %q contains a profile without an id", entity.ErrInvalidCatalog, source)
		case !catalogIDPattern.MatchString(e.ID):
			return nil, fmt.Errorf("%w: profile declares invalid id %q (use lowercase letters, digits, '_' or '-')", entity.ErrInvalidCatalog, e.ID)
		}
		out = append(out, entity.Profile{ID: e.ID, Name: e.Name, Description: e.Description, Requirements: e.Components})
	}
	if err := out.Validate(); err != nil {
		return nil, fmt.Errorf("%w: catalog %q: %v", entity.ErrInvalidCatalog, source, err)
	}
	slog.Debug("catalog profiles parsed", "source", source, "count", len(out))
	return out, nil
}

func (c *catalog) List() []entity.Component {
	out := make([]entity.Component, len(c.components))
	copy(out, c.components)
	return out
}

func (c *catalog) Games() []entity.Game {
	out := make([]entity.Game, len(c.games))
	copy(out, c.games)
	return out
}

func (c *catalog) FindByID(id string) (entity.Component, bool) {
	comp, ok := c.byID[id]
	return comp, ok
}

func (c *catalog) Catalogs() []entity.Catalog {
	out := make([]entity.Catalog, len(c.catalogs))
	copy(out, c.catalogs)
	return out
}

func (c *catalog) Profiles() []entity.Profile {
	out := make([]entity.Profile, len(c.profiles))
	copy(out, c.profiles)
	return out
}

func (c *catalog) FindProfile(id string) (entity.Profile, bool) {
	p, ok := c.profileByID[id]
	return p, ok
}
