package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// LoadCatalogs loads the effective component catalog. The default catalog
// (embedded components.yaml, or the user-managed file beside the executable)
// always acts as the primary catalog with bare component IDs. Every explicitly
// requested source is loaded after it and composed with catalog-qualified
// component IDs ("catalogID:componentID"), so external/community catalogs can
// declare overlapping local IDs without collisions.
//
// A source is either a local YAML file path or an HTTPS URL. Remote catalogs
// are fetched over HTTPS, size-limited and cached on disk with the given TTL;
// forceRefresh bypasses a fresh cache entry. Network failures are reported as
// entity.ErrRemoteCatalogFetch (with a stale-cache fallback), while schema
// problems are reported as entity.ErrInvalidCatalog.
func LoadCatalogs(sources []string, ttl time.Duration, forceRefresh bool) (port.ComponentCatalog, error) {
	primary, err := defaultCatalog()
	if err != nil {
		return nil, fmt.Errorf("load default catalog: %w", err)
	}

	catalogs := []entity.Catalog{primary}
	for _, ref := range sources {
		cat, err := loadSource(ref, ttl, forceRefresh)
		if err != nil {
			return nil, fmt.Errorf("load catalog %q: %w", ref, err)
		}
		catalogs = append(catalogs, cat)
	}

	composed, err := wrapComposed(catalogs)
	if err != nil {
		return nil, err
	}
	slog.Info("component catalogs loaded",
		"catalogs", len(catalogs),
		"explicit", len(sources),
		"components", len(composed.List()),
	)
	return composed, nil
}

// loadSource loads one catalog reference: a local file path, a file:// URL or
// an HTTPS URL. Anything that resolves to a URL with a non-https scheme is
// rejected with entity.ErrUnsupportedCatalogScheme.
func loadSource(ref string, ttl time.Duration, forceRefresh bool) (entity.Catalog, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return entity.Catalog{}, fmt.Errorf("%w: empty catalog source", entity.ErrInvalidCatalog)
	}

	if u, err := url.Parse(ref); err == nil && u.Scheme != "" {
		switch {
		case strings.EqualFold(u.Scheme, "https"):
			return loadRemoteCatalog(ref, ttl, forceRefresh)
		case strings.EqualFold(u.Scheme, "file"):
			return loadLocalCatalog(u.Path)
		case len(u.Scheme) == 1:
			// Windows drive letters (C:\...) parse with a one-letter scheme.
			return loadLocalCatalog(ref)
		case strings.EqualFold(u.Scheme, "http"):
			return entity.Catalog{}, fmt.Errorf("%w: %q (remote catalogs must use https)", entity.ErrUnsupportedCatalogScheme, ref)
		default:
			return entity.Catalog{}, fmt.Errorf("%w: %q (only https URLs and local paths are allowed)", entity.ErrUnsupportedCatalogScheme, ref)
		}
	}

	return loadLocalCatalog(ref)
}

// loadLocalCatalog parses a local YAML catalog file.
func loadLocalCatalog(path string) (entity.Catalog, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return entity.Catalog{}, fmt.Errorf("read catalog file: %w", err)
	}
	slog.Info("loading local component catalog", "path", path)
	return parseCatalog(contents, path, entity.CatalogSourceLocal)
}
