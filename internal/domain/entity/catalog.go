package entity

import (
	"fmt"
	"strings"
)

// CatalogSourceKind identifies where a catalog came from. It drives
// provenance reporting and, together with the catalog ID, the namespace used
// to qualify component IDs during composition.
type CatalogSourceKind string

// Catalog source origins.
const (
	// CatalogSourceEmbedded is the catalog compiled into the binary.
	CatalogSourceEmbedded CatalogSourceKind = "embedded"
	// CatalogSourceLocal is a catalog loaded from a local YAML file.
	CatalogSourceLocal CatalogSourceKind = "local"
	// CatalogSourceRemote is a catalog fetched from a remote HTTPS URL.
	CatalogSourceRemote CatalogSourceKind = "remote"
)

// Catalog is a named, versioned collection of components contributed by a
// single source (embedded, a local YAML file or a remote HTTPS URL). It is
// the first-class representation of one catalog; multiple catalogs are
// composed by ComposeCatalogs into the effective component catalog the
// application operates on.
type Catalog struct {
	// ID is the namespace used to qualify the component IDs of this catalog
	// when it is composed as a secondary catalog (e.g. "csdm" yields
	// "csdm:csdm_mod"). The primary catalog keeps an empty ID so its
	// components keep bare IDs (backward compatible with --component rehlds).
	ID string
	// Name is a human-readable catalog name shown in provenance/UI.
	Name string
	// Version is the catalog metadata version (optional).
	Version string
	// Description is an optional human-readable catalog description.
	Description string
	// Source is the origin of the catalog: a local file path or HTTPS URL.
	// It is empty for the embedded catalog.
	Source string
	// SourceKind classifies the origin (embedded/local/remote).
	SourceKind CatalogSourceKind
	// Games are the games this catalog targets, in declaration order. They
	// give the catalog's components declarative compatibility metadata; when a
	// catalog declares no games block, games are derived from the components'
	// own games declarations (see ComposeGames).
	Games []Game
	// Components are the catalog entries in declaration order.
	Components []Component
	// Profiles are the reusable desired stacks this catalog declares, in
	// declaration order. Profiles reference components by id and never
	// duplicate component definitions; composition rules for profiles across
	// multiple catalogs follow the component rules (see ComposeCatalogs).
	Profiles Profiles
}

// Describe returns a short origin label for logs and errors.
func (c Catalog) Describe() string {
	switch {
	case c.Source != "":
		return c.Source
	case c.Name != "":
		return c.Name
	case c.ID != "":
		return c.ID
	default:
		return "embedded catalog"
	}
}

// ComposeCatalogs merges one or more catalogs into the effective component
// list. Composition rules are deterministic:
//
//   - The first catalog is the primary catalog; its components keep their bare
//     IDs so the default (embedded/external) catalog stays backward compatible.
//   - Every subsequent (secondary) catalog must declare a non-empty ID; its
//     component IDs are qualified as "catalogID:componentID" so catalogs can
//     define overlapping local IDs without collisions.
//   - Component order follows catalog order, then declaration order inside a
//     catalog.
//
// ComposeCatalogs returns an error for: empty catalog lists, missing or
// duplicate secondary catalog IDs, empty component IDs and duplicate effective
// component IDs.
func ComposeCatalogs(catalogs []Catalog) ([]Component, error) {
	if len(catalogs) == 0 {
		return nil, ErrNoCatalogs
	}

	ids := make(map[string]Catalog, len(catalogs))
	for i, cat := range catalogs {
		if i == 0 {
			continue // the primary catalog may stay anonymous
		}
		if cat.ID == "" {
			return nil, fmt.Errorf("%w: catalog %q has no id; add a catalog: { id: ... } header to qualify its component ids", ErrMissingCatalogID, cat.Describe())
		}
		if prev, ok := ids[cat.ID]; ok {
			return nil, fmt.Errorf("%w: catalogs %q and %q both use id %q; ids must be unique", ErrDuplicateCatalogID, prev.Describe(), cat.Describe(), cat.ID)
		}
		ids[cat.ID] = cat
	}

	out := make([]Component, 0, len(catalogs))
	seen := make(map[string]string, len(catalogs))
	for i, cat := range catalogs {
		for _, c := range cat.Components {
			if strings.TrimSpace(c.ID) == "" {
				return nil, fmt.Errorf("%w: catalog %q contains a component without an id", ErrInvalidCatalog, cat.Describe())
			}
			if i > 0 {
				c.CatalogID = cat.ID
				c.ID = cat.ID + ":" + c.ID
			}
			if prev, ok := seen[c.ID]; ok {
				return nil, fmt.Errorf("%w: component id %q is defined by both %s and %s", ErrDuplicateComponentID, c.ID, prev, cat.Describe())
			}
			seen[c.ID] = cat.Describe()
			out = append(out, c)
		}
	}

	return out, nil
}

// ComposeProfiles merges the profiles declared by the source catalogs into the
// effective profile list, mirroring the ComposeCatalogs rules:
//
//   - The primary catalog's profile ids stay bare; every secondary catalog's
//     profile ids are qualified as "catalogID:profileID" so catalogs can ship
//     overlapping local names without collisions.
//   - Profile requirements referencing a component of their OWN catalog are
//     rewritten to the qualified component id during composition; references
//     that do not match a local component stay verbatim and are resolved
//     against the composed catalog later (e.g. a stack mixing its own
//     components with the primary catalog's "rehlds").
//   - Profile order follows catalog order, then declaration order.
//
// ComposeProfiles returns an error for duplicate effective profile ids and
// invalid profile declarations. It does NOT verify that referenced components
// exist — unknown ids surface during resolution so stale stacks fail against
// the effective catalog with resolver context.
func ComposeProfiles(catalogs []Catalog) ([]Profile, error) {
	var out []Profile
	seen := make(map[string]string)
	for i, cat := range catalogs {
		local := make(map[string]bool, len(cat.Components))
		if i > 0 {
			for _, c := range cat.Components {
				local[c.ID] = true
			}
		}
		for _, p := range cat.Profiles {
			if i > 0 {
				p.ID = cat.ID + ":" + p.ID
				for j, req := range p.Requirements {
					// Requirement references may carry a scalar pin suffix
					// ("id@version"); qualify the id part only and keep the
					// pin intact.
					id, pin := splitRequirementRef(req.ID)
					if !local[id] {
						continue
					}
					p.Requirements[j].ID = cat.ID + ":" + id
					if req.Version == "" && pin != "" {
						p.Requirements[j].Version = pin
					}
				}
			}
			if prev, ok := seen[p.ID]; ok {
				return nil, fmt.Errorf("%w: profiles %q and %q both use id %q; ids must be unique", ErrDuplicateProfileID, prev, cat.Describe(), p.ID)
			}
			seen[p.ID] = cat.Describe()
			out = append(out, p)
		}
	}
	if err := Profiles(out).Validate(); err != nil {
		return nil, err
	}
	return out, nil
}

// splitRequirementRef separates an "id@version" requirement reference into its
// id part and its exact-pin part ("" when no pin is present).
func splitRequirementRef(ref string) (string, string) {
	at := strings.LastIndex(ref, "@")
	if at < 0 {
		return ref, ""
	}
	return ref[:at], ref[at+1:]
}
