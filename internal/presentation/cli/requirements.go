package cli

import (
	"fmt"
	"strings"
)

// componentRequirement is one parsed --component entry: a component id plus an
// optional exact version pin. An empty version keeps the legacy latest-release
// behavior for that component.
type componentRequirement struct {
	id      string
	version string
}

// parseComponentRequirements splits a --component value into entries. Each
// entry is "id@version"; a bare id keeps the latest-release default. Blank
// entries are skipped. Malformed entries — empty ids, empty versions or more
// than one '@' — fail with a clear error so a typo never silently downloads a
// different release.
func parseComponentRequirements(raw string) ([]componentRequirement, error) {
	parts := strings.Split(raw, ",")
	out := make([]componentRequirement, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Count(part, "@") > 1 {
			return nil, fmt.Errorf("invalid component %q: use \"id@version\" with a single '@'", part)
		}
		if idx := strings.IndexByte(part, '@'); idx >= 0 {
			id := strings.TrimSpace(part[:idx])
			version := strings.TrimSpace(part[idx+1:])
			if id == "" {
				return nil, fmt.Errorf("invalid component %q: empty component id", part)
			}
			if version == "" {
				return nil, fmt.Errorf("invalid component %q: empty version (use \"id\" for the latest release)", part)
			}
			out = append(out, componentRequirement{id: id, version: version})
			continue
		}
		out = append(out, componentRequirement{id: part})
	}
	return out, nil
}

// hasExplicitVersion reports whether any requirement pins an explicit version.
// A pinned selection routes the whole run through the shared resolver instead
// of the legacy latest-only component list.
func hasExplicitVersion(rs []componentRequirement) bool {
	for _, r := range rs {
		if r.version != "" {
			return true
		}
	}
	return false
}
