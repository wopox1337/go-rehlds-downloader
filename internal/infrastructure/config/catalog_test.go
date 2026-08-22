package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestNewCatalogLoadsEmbeddedCatalog(t *testing.T) {
	catalog, err := NewCatalog()
	if err != nil {
		t.Fatalf("expected embedded catalog to load, got error: %v", err)
	}

	components := catalog.List()
	if len(components) == 0 {
		t.Fatal("expected embedded catalog to contain components")
	}
	if components[0].ID != "rehlds" {
		t.Fatalf("expected first embedded component id to be rehlds, got %q", components[0].ID)
	}
}

func TestNewCatalogRejectsDownloadPath(t *testing.T) {
	catalog, err := newCatalog([]byte("components:\n  - id: custom\n    name: Custom\n    sources:\n      - url: https://example.com/archive.zip\n    download_path: ./custom_output\n"))
	if err == nil {
		t.Fatal("expected an error for superseded download_path")
	}
	if !strings.Contains(err.Error(), "download_path") {
		t.Errorf("error must point to the download_path migration, got %q", err)
	}

	if catalog != nil {
		t.Fatal("no catalog must be returned on a legacy config")
	}
}

func TestNewCatalogParsesSourceKind(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    sources:
      - kind: github
        url: https://github.com/owner/repo
      - url: https://example.com/archive.zip
`))
	if err != nil {
		t.Fatalf("newCatalog: %v", err)
	}

	component, ok := catalog.FindByID("custom")
	if !ok {
		t.Fatal("expected custom component")
	}
	if len(component.Sources) != 2 {
		t.Fatalf("sources = %d, want 2", len(component.Sources))
	}
	if got := component.Sources[0].Kind; got != "github" {
		t.Errorf("sources[0].Kind = %q, want github", got)
	}
	if got := component.Sources[1].Kind; got != "" {
		t.Errorf("sources[1].Kind = %q, want empty (untyped)", got)
	}
}

func TestEmbeddedCatalogDeclaresKinds(t *testing.T) {
	catalog, err := NewCatalog()
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	for _, comp := range catalog.List() {
		for _, src := range comp.Sources {
			if src.Kind == "" {
				t.Errorf("component %s source %s has no kind", comp.ID, src.URL)
			}
		}
	}
}

func TestExportEmbeddedCatalogTo(t *testing.T) {
	path := filepath.Join(t.TempDir(), externalCatalogFilename)
	if err := exportEmbeddedCatalogTo(path); err != nil {
		t.Fatalf("exportEmbeddedCatalogTo: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read exported catalog: %v", err)
	}
	if string(got) != string(componentsYAML) {
		t.Error("exported catalog does not match embedded catalog")
	}

	err = exportEmbeddedCatalogTo(path)
	if err == nil {
		t.Fatal("expected existing catalog export to fail")
	}
	if errors.Is(err, os.ErrExist) {
		t.Fatal("expected a descriptive error, not the raw os.ErrExist")
	}
}

func TestNewCatalogParsesInstallPlan(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
    install_plan:
      - op: extract
        from: addons/*.so
        to: "{{ .GameDir }}/addons/"
      - op: patch
        file: "{{ .GameDir }}/plugins.ini"
        action: append_unique
        value: linux addons/custom.so
`))
	if err != nil {
		t.Fatalf("newCatalog: %v", err)
	}

	component, ok := catalog.FindByID("custom")
	if !ok {
		t.Fatal("expected custom component")
	}
	ops := component.InstallPlan
	if len(ops) != 2 {
		t.Fatalf("install_plan ops = %d, want 2", len(ops))
	}
	if ops[0].Kind != "extract" || ops[0].From != "addons/*.so" {
		t.Errorf("ops[0] = %+v, want extract op", ops[0])
	}
	if ops[1].Kind != "patch" || ops[1].Action != "append_unique" {
		t.Errorf("ops[1] = %+v, want append_unique patch", ops[1])
	}
}

func TestNewCatalogRejectsLegacyInstallFields(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
    install_mappings:
      - from: addons/*.so
        to: addons/
`))
	if err == nil {
		t.Fatal("expected an error for superseded install_mappings")
	}
	if !strings.Contains(err.Error(), "install_plan") {
		t.Errorf("error must point to the install_plan migration, got %q", err)
	}

	if catalog != nil {
		t.Fatal("no catalog must be returned on a legacy config")
	}
}

func TestNewCatalogRejectsInvalidInstallPlan(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
    install_plan:
      - op: rmrf
        path: /
`))
	if err == nil {
		t.Fatal("expected an error for an invalid install_plan")
	}
	if !strings.Contains(err.Error(), "custom") || !strings.Contains(err.Error(), "unknown install op") {
		t.Errorf("error must name the component and the bad op, got %q", err)
	}

	if catalog != nil {
		t.Fatal("no catalog must be returned on an invalid plan")
	}
}

func TestEmbeddedCatalogPlansAreValid(t *testing.T) {
	catalog, err := NewCatalog()
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}

	for _, comp := range catalog.List() {
		if err := comp.InstallPlan.Validate(); err != nil {
			t.Errorf("component %s: invalid install_plan: %v", comp.ID, err)
		}
	}
}

func TestNewCatalogParsesGames(t *testing.T) {
	catalog, err := newCatalog([]byte(`catalog:
  id: custom
  name: Custom catalog
games:
  - id: valve
    name: Half-Life
    dir: valve
  - id: cstrike
    name: Counter-Strike 1.6
components:
  - id: custom
    name: Custom
    games: [valve]
    sources:
      - url: https://example.com/archive.zip
`))
	if err != nil {
		t.Fatalf("newCatalog: %v", err)
	}

	games := catalog.Games()
	if len(games) != 2 {
		t.Fatalf("games = %d, want 2", len(games))
	}
	if games[0].ID != "valve" || games[0].Name != "Half-Life" || games[0].Dir != "valve" {
		t.Errorf("games[0] = %+v, want valve/Half-Life", games[0])
	}
	if games[1].ID != "cstrike" {
		t.Errorf("games[1].ID = %q, want cstrike", games[1].ID)
	}
}

func TestNewCatalogRejectsDuplicateGameID(t *testing.T) {
	catalog, err := newCatalog([]byte(`games:
  - id: valve
  - id: valve
components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
`))
	if err == nil {
		t.Fatal("expected an error for duplicate game ids")
	}
	if !errors.Is(err, entity.ErrInvalidCatalog) {
		t.Errorf("error must wrap ErrInvalidCatalog, got %v", err)
	}
	if catalog != nil {
		t.Fatal("no catalog must be returned on a duplicate game id")
	}
}

func TestNewCatalogRejectsUnknownGameReference(t *testing.T) {
	catalog, err := newCatalog([]byte(`games:
  - id: valve
components:
  - id: custom
    name: Custom
    games: [cstrike]
    sources:
      - url: https://example.com/archive.zip
`))
	if err == nil {
		t.Fatal("expected an error for an unknown game reference")
	}
	if !errors.Is(err, entity.ErrInvalidCatalog) {
		t.Errorf("error must wrap ErrInvalidCatalog, got %v", err)
	}
	if !strings.Contains(err.Error(), "cstrike") {
		t.Errorf("error must name the unknown game, got %q", err)
	}
	if catalog != nil {
		t.Fatal("no catalog must be returned on an unknown game reference")
	}
}

func TestNewCatalogAllowsUndeclaredGamesWithoutRegistry(t *testing.T) {
	// Without a games registry the legacy free-form behavior is kept: any
	// component game id is accepted because no compatibility contract is
	// declared. The effective game list derives those ids on the fly so
	// compatibility checks and the game step still see them.
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    games: [valve, cstrike]
    sources:
      - url: https://example.com/archive.zip
`))
	if err != nil {
		t.Fatalf("newCatalog: %v", err)
	}
	games := catalog.Games()
	if len(games) != 2 {
		t.Fatalf("games = %d, want 2 (derived)", len(games))
	}
	if games[0].ID != "valve" || games[1].ID != "cstrike" {
		t.Errorf("games = %v, want valve then cstrike", []string{games[0].ID, games[1].ID})
	}
}

func TestNewCatalogParsesVersions(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
    versions:
      - version: "1.0.0"
        name: First stable
        description: initial release line
        dependencies:
          - id: metamod_r
            constraint: "^2.0.0"
          - id: reapi
            constraint: ">=1.3.0"
            optional: true
      - version: "2.0.0"
        yanked: true
        yanked_reason: broken builds, use 1.0.0
`))
	if err != nil {
		t.Fatalf("newCatalog: %v", err)
	}

	component, ok := catalog.FindByID("custom")
	if !ok {
		t.Fatal("expected custom component")
	}
	if len(component.Versions) != 2 {
		t.Fatalf("versions = %d, want 2", len(component.Versions))
	}

	v := component.Versions[0]
	if v.Version != "1.0.0" || v.Name != "First stable" || v.Description != "initial release line" {
		t.Errorf("versions[0] = %+v, want the 1.0.0 metadata", v)
	}
	if len(v.Dependencies) != 2 || v.Dependencies[0].ID != "metamod_r" || v.Dependencies[0].Optional {
		t.Errorf("versions[0].Dependencies = %+v, want metamod_r then reapi", v.Dependencies)
	}
	if v.Dependencies[0].Constraint != "^2.0.0" {
		t.Errorf("metamod_r constraint = %q, want the constraint reference preserved", v.Dependencies[0].Constraint)
	}
	if !v.Dependencies[1].Optional {
		t.Error("reapi dependency must be optional")
	}
	if v.Dependencies[1].Constraint != ">=1.3.0" {
		t.Errorf("reapi constraint = %q, want >=1.3.0", v.Dependencies[1].Constraint)
	}

	v2 := component.Versions[1]
	if v2.Version != "2.0.0" || !v2.Yanked || v2.YankedReason == "" {
		t.Errorf("versions[1] = %+v, want the yanked 2.0.0", v2)
	}
}

func TestNewCatalogRejectsEmptyVersionsList(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
    versions: []
`))
	if err == nil {
		t.Fatal("expected an error for an empty versions list")
	}
	if !errors.Is(err, entity.ErrInvalidCatalog) {
		t.Errorf("err must wrap ErrInvalidCatalog, got %v", err)
	}
	if !strings.Contains(err.Error(), "custom") || !strings.Contains(err.Error(), "empty versions list") {
		t.Errorf("err must name the component and the bad versions list, got %q", err)
	}
	if catalog != nil {
		t.Fatal("no catalog must be returned on invalid version metadata")
	}
}

func TestNewCatalogRejectsDuplicateVersions(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
    versions:
      - version: "1.0.0"
      - version: "1.0.0"
`))
	if err == nil {
		t.Fatal("expected an error for duplicate version ids")
	}
	if !errors.Is(err, entity.ErrInvalidCatalog) {
		t.Errorf("err must wrap ErrInvalidCatalog, got %v", err)
	}
	if !strings.Contains(err.Error(), `duplicate version id "1.0.0"`) {
		t.Errorf("err = %q, want duplicate version error", err)
	}
	if catalog != nil {
		t.Fatal("no catalog must be returned on invalid version metadata")
	}
}

func TestNewCatalogRejectsDependencyWithoutID(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
    versions:
      - version: "1.0.0"
        dependencies:
          - optional: true
`))
	if err == nil {
		t.Fatal("expected an error for a dependency without an id")
	}
	if !errors.Is(err, entity.ErrInvalidCatalog) {
		t.Errorf("err must wrap ErrInvalidCatalog, got %v", err)
	}
	if !strings.Contains(err.Error(), "dependency without an id") {
		t.Errorf("err = %q, want dependency id error", err)
	}
	if catalog != nil {
		t.Fatal("no catalog must be returned on invalid version metadata")
	}
}

func TestNewCatalogParsesProfiles(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: rehlds
    name: ReHLDS
    sources:
      - url: https://example.com/rehlds.zip
  - id: amxmodx
    name: AMX Mod X
    sources:
      - url: https://example.com/amxmodx.zip
profiles:
  - id: minimal
    name: Minimal server
    description: just the dedicated server
    components: [rehlds]
  - id: full
    name: Full stack
    components:
      - rehlds
      - id: amxmodx
        constraint: "^1.10.0"
      - id: rehlds_bots
        version: "1.0.0"
`))
	if err != nil {
		t.Fatalf("newCatalog: %v", err)
	}

	// Profiles are catalog metadata; the composed component list must stay
	// untouched by the profiles block.
	if got := len(catalog.List()); got != 2 {
		t.Fatalf("components = %d, want 2", got)
	}
	cats := catalog.Catalogs()
	if len(cats) != 1 || len(cats[0].Profiles) != 2 {
		t.Fatalf("expected one catalog with 2 profiles, got %+v", cats)
	}

	minimal := cats[0].Profiles[0]
	if minimal.ID != "minimal" || minimal.Name != "Minimal server" || minimal.Description != "just the dedicated server" {
		t.Errorf("profiles[0] = %+v, want the minimal metadata", minimal)
	}
	if len(minimal.Requirements) != 1 || minimal.Requirements[0].ID != "rehlds" {
		t.Errorf("minimal.Requirements = %+v, want [rehlds]", minimal.Requirements)
	}

	full := cats[0].Profiles[1]
	if full.ID != "full" || full.Name != "Full stack" {
		t.Errorf("profiles[1] = %+v, want the full metadata", full)
	}
	reqs := full.Requirements
	if len(reqs) != 3 {
		t.Fatalf("full.Requirements = %+v, want 3 entries", reqs)
	}
	if reqs[0].ID != "rehlds" || reqs[0].Version != "" || reqs[0].Constraint != "" {
		t.Errorf("full.Requirements[0] = %+v, want the bare shorthand", reqs[0])
	}
	if reqs[1].ID != "amxmodx" || reqs[1].Constraint != "^1.10.0" {
		t.Errorf("full.Requirements[1] = %+v, want amxmodx with ^1.10.0", reqs[1])
	}
	if reqs[2].ID != "rehlds_bots" || reqs[2].Version != "1.0.0" {
		t.Errorf("full.Requirements[2] = %+v, want pinned rehlds_bots", reqs[2])
	}
}

func TestNewCatalogExposesProfiles(t *testing.T) {
	catalog, err := newCatalog([]byte(`components:
  - id: rehlds
    name: ReHLDS
    sources:
      - url: https://example.com/rehlds.zip
  - id: amxmodx
    name: AMX Mod X
    sources:
      - url: https://example.com/amxmodx.zip
profiles:
  - id: minimal
    components: [rehlds]
  - id: full
    components: [rehlds, amxmodx]
`))
	if err != nil {
		t.Fatalf("newCatalog: %v", err)
	}

	profiles := catalog.Profiles()
	if len(profiles) != 2 || profiles[0].ID != "minimal" || profiles[1].ID != "full" {
		t.Fatalf("profiles = %+v, want minimal then full", profiles)
	}
	p, ok := catalog.FindProfile("full")
	if !ok {
		t.Fatal("expected the full profile to be found")
	}
	if len(p.Requirements) != 2 {
		t.Errorf("full requirements = %d, want 2", len(p.Requirements))
	}
	if _, ok := catalog.FindProfile("missing"); ok {
		t.Error("unknown profile must not be found")
	}
}

func TestNewCatalogRejectsInvalidProfile(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name: "duplicate profile ids",
			yaml: `components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
profiles:
  - id: full
    components: [custom]
  - id: full
    components: [custom]
`,
			wantErr: `duplicate profile id "full"`,
		},
		{
			name: "profile without requirements",
			yaml: `components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
profiles:
  - id: empty
`,
			wantErr: `profile "empty" has no component requirements`,
		},
		{
			name: "invalid profile id charset",
			yaml: `components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
profiles:
  - id: "Full Stack!"
    components: [custom]
`,
			wantErr: `invalid id "Full Stack!"`,
		},
		{
			name: "requirement without id",
			yaml: `components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
profiles:
  - id: broken
    components:
      - version: "1.0.0"
`,
			wantErr: "empty component id",
		},
		{
			name: "version and constraint together",
			yaml: `components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
profiles:
  - id: ambiguous
    components:
      - id: custom
        version: "1.0.0"
        constraint: "^1.0.0"
`,
			wantErr: `component "custom" declares both an exact version "1.0.0" and a constraint "^1.0.0"`,
		},
		{
			name: "duplicate requirement inside profile",
			yaml: `components:
  - id: custom
    name: Custom
    sources:
      - url: https://example.com/archive.zip
profiles:
  - id: dup
    components: [custom, custom]
`,
			wantErr: `declares duplicate component requirement "custom"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			catalog, err := newCatalog([]byte(tt.yaml))
			if err == nil {
				t.Fatal("expected an error for an invalid profile")
			}
			if !errors.Is(err, entity.ErrInvalidCatalog) {
				t.Errorf("err must wrap ErrInvalidCatalog, got %v", err)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q must contain %q", err, tt.wantErr)
			}
			if catalog != nil {
				t.Fatal("no catalog must be returned on an invalid profile")
			}
		})
	}
}
