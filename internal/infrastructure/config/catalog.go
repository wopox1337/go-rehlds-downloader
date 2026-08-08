package config

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

//go:embed components.json
var componentsJSON []byte

type catalog struct {
	components []entity.Component
	byID       map[string]entity.Component
}

type componentsFile struct {
	Components []componentEntry `json:"components"`
}

type componentEntry struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	GitHubRepo   string `json:"github_repo"`
	DownloadPath string `json:"download_path"`
}

// NewCatalog loads the embedded component registry.
func NewCatalog() (port.ComponentCatalog, error) {
	var file componentsFile
	if err := json.Unmarshal(componentsJSON, &file); err != nil {
		return nil, fmt.Errorf("parse components config: %w", err)
	}

	components := make([]entity.Component, 0, len(file.Components))
	byID := make(map[string]entity.Component, len(file.Components))

	for _, entry := range file.Components {
		c := entity.Component{
			ID:           entry.ID,
			Name:         entry.Name,
			GitHubRepo:   entry.GitHubRepo,
			DownloadPath: entry.DownloadPath,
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
