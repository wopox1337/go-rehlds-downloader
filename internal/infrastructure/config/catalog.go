package config

import (
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	"gopkg.in/yaml.v3"
)

//go:embed components.yaml
var componentsYAML []byte

const externalCatalogFilename = "components.yaml"

type catalog struct {
	components []entity.Component
	byID       map[string]entity.Component
}

type componentsFile struct {
	Components []componentEntry `json:"components" yaml:"components"`
}

type sourceEntry struct {
	Kind         string `json:"kind,omitempty" yaml:"kind,omitempty"`
	URL          string `json:"url" yaml:"url"`
	OS           string `json:"os,omitempty" yaml:"os,omitempty"`
	Variant      string `json:"variant,omitempty" yaml:"variant,omitempty"`
	AssetPattern string `json:"asset_pattern,omitempty" yaml:"asset_pattern,omitempty"`
}

type componentEntry struct {
	ID             string             `json:"id" yaml:"id"`
	Name           string             `json:"name" yaml:"name"`
	Sources        []sourceEntry      `json:"sources" yaml:"sources"`
	Games          []string           `json:"games,omitempty" yaml:"games,omitempty"`
	Kind           string             `json:"kind,omitempty" yaml:"kind,omitempty"`
	SupportedOS    []string           `json:"supported_os,omitempty" yaml:"supported_os,omitempty"`
	SupportedGames []string           `json:"supported_games,omitempty" yaml:"supported_games,omitempty"`
	DownloadPath   string             `json:"download_path,omitempty" yaml:"download_path,omitempty"`
	InstallPlan    entity.InstallPlan `json:"install_plan,omitempty" yaml:"install_plan,omitempty"`

	// Legacy pre-install_plan keys, parsed only to reject them with a
	// migration hint instead of silently ignoring them in old catalogs.
	LegacyInstallMappings []legacyMapping `json:"install_mappings,omitempty" yaml:"install_mappings,omitempty"`
	LegacyConfigPatches   []legacyPatch   `json:"config_patches,omitempty" yaml:"config_patches,omitempty"`
}

// legacyMapping mirrors the superseded install_mappings entry shape.
type legacyMapping struct {
	From string `json:"from" yaml:"from"`
	To   string `json:"to" yaml:"to"`
	OS   string `json:"os,omitempty" yaml:"os,omitempty"`
}

// legacyPatch mirrors the superseded config_patches entry shape.
type legacyPatch struct {
	File   string `json:"file" yaml:"file"`
	Action string `json:"action" yaml:"action"`
	Key    string `json:"key,omitempty" yaml:"key,omitempty"`
	Value  string `json:"value" yaml:"value"`
	OS     string `json:"os,omitempty" yaml:"os,omitempty"`
}

// NewCatalog loads components.yaml next to the executable when it exists,
// otherwise it uses the catalog embedded in the binary.
func NewCatalog() (port.ComponentCatalog, error) {
	path, err := externalCatalogPath()
	if err != nil {
		return nil, fmt.Errorf("resolve external components config path: %w", err)
	}

	contents, err := os.ReadFile(path)
	if err == nil {
		slog.Info("loading external component catalog", "path", path)
		return newCatalog(contents)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read external components config %q: %w", path, err)
	}

	slog.Debug("loading embedded component catalog")
	return newCatalog(componentsYAML)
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

func newCatalog(contents []byte) (port.ComponentCatalog, error) {
	var file componentsFile
	if err := yaml.Unmarshal(contents, &file); err != nil {
		return nil, fmt.Errorf("parse components config: %w", err)
	}

	components := make([]entity.Component, 0, len(file.Components))
	byID := make(map[string]entity.Component, len(file.Components))

	for _, entry := range file.Components {
		c := entity.Component{
			ID:             entry.ID,
			Name:           entry.Name,
			Games:          entry.Games,
			Kind:           entity.ComponentKind(entry.Kind),
			DownloadPath:   entry.DownloadPath,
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
			return nil, fmt.Errorf("component %q: invalid install_plan: %w", entry.ID, err)
		}
		// install_mappings/config_patches are superseded by install_plan;
		// reject them explicitly so old catalogs do not silently install nothing.
		if len(entry.LegacyInstallMappings) > 0 || len(entry.LegacyConfigPatches) > 0 {
			return nil, fmt.Errorf("component %q uses superseded install_mappings/config_patches fields; migrate them to a declarative install_plan (op: extract / op: patch)", entry.ID)
		}
		c.InstallPlan = entry.InstallPlan

		// populate Sources — map sourceEntry -> entity.ComponentSource
		if len(entry.Sources) > 0 {
			sources := make([]entity.ComponentSource, 0, len(entry.Sources))
			for _, s := range entry.Sources {
				sources = append(sources, entity.ComponentSource{
					Kind:         entity.SourceKind(s.Kind),
					URL:          s.URL,
					OS:           entity.OS(s.OS),
					Variant:      s.Variant,
					AssetPattern: s.AssetPattern,
				})
			}
			c.Sources = sources
		}

		components = append(components, c)
		byID[c.ID] = c
	}

	slog.Debug("component catalog loaded", "count", len(components))
	return &catalog{components: components, byID: byID}, nil
}

func (c *catalog) List() []entity.Component {
	out := make([]entity.Component, len(c.components))
	copy(out, c.components)
	return out
}

func (c *catalog) FindByID(id string) (entity.Component, bool) {
	comp, ok := c.byID[id]
	return comp, ok
}
