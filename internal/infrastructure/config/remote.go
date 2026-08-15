package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/cache"
)

const (
	// maxRemoteCatalogBytes caps how much of a remote catalog is read; a
	// bigger response is rejected so an unbounded remote cannot exhaust memory.
	maxRemoteCatalogBytes = 1 << 20 // 1 MiB
	// maxRemoteCatalogRedirects bounds the redirect chain.
	maxRemoteCatalogRedirects = 10
	// catalogCacheFileName stores the fetched remote catalog bodies.
	catalogCacheFileName = ".catalog-cache.json"
	catalogCacheVersion  = 1
)

// catalogHTTPClient is used for remote catalog fetches. HTTPS is enforced at
// the URL level and on every redirect so a catalog host cannot downgrade the
// connection to plain HTTP.
var catalogHTTPClient = &http.Client{
	Timeout: 30 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRemoteCatalogRedirects {
			return fmt.Errorf("stopped after %d redirects", maxRemoteCatalogRedirects)
		}
		if !strings.EqualFold(req.URL.Scheme, "https") {
			return fmt.Errorf("redirect to non-https URL %s", req.URL)
		}
		return nil
	},
}

// catalogCacheEntry is the persisted body of one remote catalog.
type catalogCacheEntry struct {
	FetchedAt time.Time `json:"fetched_at"`
	Content   string    `json:"content"`
}

// catalogCacheFile is the on-disk layout of the remote catalog cache.
type catalogCacheFile struct {
	Version  int                          `json:"version"`
	Catalogs map[string]catalogCacheEntry `json:"catalogs"`
}

// loadRemoteCatalog fetches a remote catalog over HTTPS (serving a fresh or
// stale disk cache entry when possible) and parses/validates it. Fetch and
// transport problems surface as entity.ErrRemoteCatalogFetch; a document that
// fails schema validation surfaces as entity.ErrInvalidCatalog.
func loadRemoteCatalog(rawURL string, ttl time.Duration, forceRefresh bool) (entity.Catalog, error) {
	cachePath, _ := cache.PathFor(catalogCacheFileName)
	return loadRemoteCatalogAt(rawURL, ttl, forceRefresh, cachePath)
}

// loadRemoteCatalogAt is loadRemoteCatalog with an explicit catalog cache path
// (used by tests for deterministic, isolated caches).
func loadRemoteCatalogAt(rawURL string, ttl time.Duration, forceRefresh bool, cachePath string) (entity.Catalog, error) {
	content, err := fetchCatalogContent(rawURL, ttl, forceRefresh, cachePath)
	if err != nil {
		return entity.Catalog{}, err
	}
	return parseCatalog([]byte(content), rawURL, entity.CatalogSourceRemote)
}

// fetchCatalogContent returns the catalog document for a URL, consulting the
// on-disk cache first and persisting fresh fetches. On a fetch error an
// expired entry is served as a best-effort fallback (mirroring the release
// cache behavior), so repeat runs stay usable during network outages.
func fetchCatalogContent(rawURL string, ttl time.Duration, forceRefresh bool, cachePath string) (string, error) {
	if ttl <= 0 {
		ttl = cache.DefaultTTL
	}

	entries := loadCatalogCache(cachePath)

	if !forceRefresh {
		if e, ok := entries[rawURL]; ok && time.Since(e.FetchedAt) < ttl {
			slog.Debug("catalog cache hit", "url", rawURL)
			return e.Content, nil
		}
	}

	content, err := fetchRemoteBody(rawURL)
	if err != nil {
		if errors.Is(err, entity.ErrRemoteCatalogTooLarge) {
			return "", err
		}
		if e, ok := entries[rawURL]; ok {
			slog.Warn("using stale cached catalog after fetch error", "url", rawURL, "error", err)
			return e.Content, nil
		}
		return "", fmt.Errorf("%w: %s: %v", entity.ErrRemoteCatalogFetch, rawURL, err)
	}

	entries[rawURL] = catalogCacheEntry{FetchedAt: time.Now(), Content: content}
	if err := persistCatalogCache(cachePath, entries); err != nil {
		slog.Warn("failed to persist catalog cache", "url", rawURL, "error", err)
	}
	slog.Debug("remote catalog fetched", "url", rawURL, "bytes", len(content))
	return content, nil
}

// fetchRemoteBody performs the HTTPS GET with a size limit.
func fetchRemoteBody(rawURL string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", "rehlds-downloader")

	resp, err := catalogHTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status %s", resp.Status)
	}

	limited := io.LimitReader(resp.Body, maxRemoteCatalogBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}
	if len(data) > maxRemoteCatalogBytes {
		return "", fmt.Errorf("%w: %d bytes (limit %d)", entity.ErrRemoteCatalogTooLarge, len(data), maxRemoteCatalogBytes)
	}
	return string(data), nil
}

// loadCatalogCache reads the remote catalog cache file. Corrupt or
// version-mismatched files are ignored and treated as an empty cache.
func loadCatalogCache(path string) map[string]catalogCacheEntry {
	if path == "" {
		return map[string]catalogCacheEntry{}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("failed to read catalog cache", "path", path, "error", err)
		}
		return map[string]catalogCacheEntry{}
	}

	var f catalogCacheFile
	if err := json.Unmarshal(data, &f); err != nil {
		slog.Warn("ignoring malformed catalog cache", "path", path, "error", err)
		return map[string]catalogCacheEntry{}
	}
	if f.Version != catalogCacheVersion || f.Catalogs == nil {
		return map[string]catalogCacheEntry{}
	}
	return f.Catalogs
}

// persistCatalogCache writes the catalog cache atomically (tmp + rename).
func persistCatalogCache(path string, entries map[string]catalogCacheEntry) error {
	if path == "" {
		return nil
	}

	data, err := json.MarshalIndent(catalogCacheFile{Version: catalogCacheVersion, Catalogs: entries}, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal catalog cache: %w", err)
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write catalog cache: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename catalog cache: %w", err)
	}
	return nil
}
