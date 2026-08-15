package entity

import "strings"

// Game describes a target game that the catalog knows how to install
// components for. The ID is the canonical identifier used in component
// compatibility declarations (games: [...]), the CLI --game flag and the
// application API. Games are catalog metadata: adding a new game must not
// require code changes in domain or usecase layers.
type Game struct {
	// ID is the canonical game id (e.g. "cstrike", "valve"). It doubles as
	// the game directory name unless Dir is set.
	ID string `json:"id" yaml:"id"`
	// Name is the human-readable display name (e.g. "Counter-Strike 1.6").
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
	// Dir is the game directory under the server root where the game's files
	// live (e.g. "valve" for Half-Life). Empty falls back to ID.
	Dir string `json:"dir,omitempty" yaml:"dir,omitempty"`
}

// DisplayName returns the human-readable game name, falling back to the id.
func (g Game) DisplayName() string {
	if g.Name != "" {
		return g.Name
	}
	return g.ID
}

// GameDir returns the install directory of the game, defaulting to its id.
func (g Game) GameDir() string {
	if g.Dir != "" {
		return g.Dir
	}
	return g.ID
}

// Target describes the installation target: the game and the platform (OS).
// An empty Game or Platform means "no constraint" (any game / every OS), which
// keeps the legacy download-everything mode working unchanged.
type Target struct {
	Game     Game
	Platform OS
}

// HasGame reports whether a specific game was selected.
func (t Target) HasGame() bool { return t.Game.ID != "" }

// HasPlatform reports whether a specific platform was selected.
func (t Target) HasPlatform() bool { return t.Platform != "" }

// Describe returns a short label for logs and errors, e.g. "game=cstrike,
// os=linux" or "any game, any platform".
func (t Target) Describe() string {
	var parts []string
	if t.HasGame() {
		parts = append(parts, "game="+t.Game.ID)
	}
	if t.HasPlatform() {
		parts = append(parts, "os="+string(t.Platform))
	}
	if len(parts) == 0 {
		return "any game, any platform"
	}
	return strings.Join(parts, ", ")
}

// ComposeGames merges the games declared by the source catalogs into the
// effective game list. Composition is deterministic:
//
//   - Declared games keep catalog order, then declaration order, and win over
//     derived ones (first catalog declaring an id provides the metadata).
//   - Any game id referenced by a component but never declared by a catalog
//     is derived on the fly so legacy catalogs without a games block keep
//     working; its display name falls back to the id.
func ComposeGames(catalogs []Catalog, components []Component) []Game {
	var out []Game
	seen := make(map[string]bool, len(catalogs))
	add := func(g Game) {
		if g.ID == "" || seen[g.ID] {
			return
		}
		seen[g.ID] = true
		out = append(out, g)
	}
	for _, cat := range catalogs {
		for _, g := range cat.Games {
			add(g)
		}
	}
	for _, c := range components {
		for _, id := range c.Games {
			add(Game{ID: id})
		}
	}
	return out
}

// GameNames returns a map of game id → display name for the given games,
// used to render human-readable compatibility reasons.
func GameNames(games []Game) map[string]string {
	out := make(map[string]string, len(games))
	for _, g := range games {
		out[g.ID] = g.DisplayName()
	}
	return out
}
