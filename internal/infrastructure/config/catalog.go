package config

import (
	_ "embed"
	"fmt"
	"log/slog"

	"gopkg.in/yaml.v3"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

//go:embed components.yaml
var componentsYAML []byte

type catalog struct {
	components []entity.Component
	byID       map[string]entity.Component
}

type componentsFile struct {
	Components []componentEntry `json:"components" yaml:"components"`
}

type sourceEntry struct {
	URL          string `json:"url" yaml:"url"`
	OS           string `json:"os,omitempty" yaml:"os,omitempty"`
	Variant      string `json:"variant,omitempty" yaml:"variant,omitempty"`
	AssetPattern string `json:"asset_pattern,omitempty" yaml:"asset_pattern,omitempty"`
}

type componentEntry struct {
	ID              string                  `json:"id" yaml:"id"`
	Name            string                  `json:"name" yaml:"name"`
	Sources         []sourceEntry           `json:"sources" yaml:"sources"`
	AssetPattern    string                  `json:"asset_pattern,omitempty" yaml:"asset_pattern,omitempty"`
	Games           []string                `json:"games,omitempty" yaml:"games,omitempty"`
	Kind            string                  `json:"kind,omitempty" yaml:"kind,omitempty"`
	SupportedOS     []string                `json:"supported_os,omitempty" yaml:"supported_os,omitempty"`
	SupportedGames  []string                `json:"supported_games,omitempty" yaml:"supported_games,omitempty"`
	DownloadPath    string                  `json:"download_path,omitempty" yaml:"download_path,omitempty"`
	InstallMappings []entity.InstallMapping `json:"install_mappings,omitempty" yaml:"install_mappings,omitempty"`
	ConfigPatches   []entity.ConfigPatch    `json:"config_patches,omitempty" yaml:"config_patches,omitempty"`
}

// NewCatalog loads the embedded component registry.
func NewCatalog() (port.ComponentCatalog, error) {
	var file componentsFile
	if err := yaml.Unmarshal(componentsYAML, &file); err != nil {
		return nil, fmt.Errorf("parse components config: %w", err)
	}

	components := make([]entity.Component, 0, len(file.Components))
	byID := make(map[string]entity.Component, len(file.Components))

	for _, entry := range file.Components {
		c := entity.Component{
			ID:             entry.ID,
			Name:           entry.Name,
			AssetPattern:   entry.AssetPattern,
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

		// copy mappings and patches
		c.InstallMappings = entry.InstallMappings
		c.ConfigPatches = entry.ConfigPatches

		// populate Sources — map sourceEntry -> entity.ComponentSource
		if len(entry.Sources) > 0 {
			sources := make([]entity.ComponentSource, 0, len(entry.Sources))
			for _, s := range entry.Sources {
				sources = append(sources, entity.ComponentSource{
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
