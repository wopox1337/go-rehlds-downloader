package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

const (
	cacheFileName = ".releases-cache.json"
	cacheVersion  = 1

	// DefaultTTL is how long a cached release is considered fresh.
	DefaultTTL = time.Hour
)

// cacheEntry is the persisted metadata of one component's latest release.
type cacheEntry struct {
	FetchedAt time.Time      `json:"fetched_at"`
	TagName   string         `json:"tag_name"`
	Assets    []entity.Asset `json:"assets"`
}

// cacheFile is the on-disk layout of the release cache.
type cacheFile struct {
	Version  int                   `json:"version"`
	Releases map[string]cacheEntry `json:"releases"`
}

// ReleaseCache wraps a ReleaseRepository with a TTL-backed on-disk cache,
// reducing GitHub API round-trips on repeat runs.
type ReleaseCache struct {
	inner        port.ReleaseRepository
	mu           sync.RWMutex
	entries      map[string]cacheEntry
	path         string
	ttl          time.Duration
	forceRefresh bool
	loaded       bool
}

// NewReleaseCache creates a cached release repository, resolving the cache
// file location next to the binary (falling back to the user cache dir).
func NewReleaseCache(inner port.ReleaseRepository, ttl time.Duration, forceRefresh bool) *ReleaseCache {
	path, ok := PathFor(cacheFileName)
	if !ok {
		slog.Warn("release cache disabled: no writable location found")
	}
	return &ReleaseCache{
		inner:        inner,
		entries:      make(map[string]cacheEntry),
		path:         path,
		ttl:          ttl,
		forceRefresh: forceRefresh,
	}
}

// NewReleaseCacheAt creates a cached release repository backed by an explicit
// cache file path (used by tests).
func NewReleaseCacheAt(inner port.ReleaseRepository, path string, ttl time.Duration, forceRefresh bool) *ReleaseCache {
	return &ReleaseCache{
		inner:        inner,
		entries:      make(map[string]cacheEntry),
		path:         path,
		ttl:          ttl,
		forceRefresh: forceRefresh,
	}
}

// GetLatestRelease returns a cached release when it is fresh, otherwise
// resolves it from the wrapped repository and persists the result. On an API
// error an expired entry is served as a best-effort fallback.
func (c *ReleaseCache) GetLatestRelease(ctx context.Context, component entity.Component, source entity.ComponentSource) (result entity.Release, resultErr error) {
	ctx, endSpan := port.BeginSpan(ctx, "op_release_cache", false)
	defer func() { endSpan(resultErr) }()
	key := cacheKey(component, source)
	c.mu.Lock()
	c.loadOnceLocked()
	if !c.forceRefresh {
		if e, ok := c.entries[key]; ok && time.Since(e.FetchedAt) < c.ttl {
			c.mu.Unlock()
			slog.Debug("release cache hit", "component", component.ID, "tag", e.TagName)
			_, hit := port.BeginSpan(ctx, "op_release_cache_hit", false)
			hit(nil)
			return e.toRelease(), nil
		}
	}
	c.mu.Unlock()

	release, err := c.inner.GetLatestRelease(ctx, component, source)
	if err != nil {
		if entity.OfficialAMXXSource(component, source) {
			return entity.Release{}, fmt.Errorf("AMX Mod X metadata: %w", err)
		}
		if stale, ok := c.stale(key); ok {
			slog.Warn("using stale cached release after api error", "component", component.ID, "error", err)
			_, staleHit := port.BeginSpan(ctx, "op_release_cache_stale", false)
			staleHit(nil)
			return stale, nil
		}
		return entity.Release{}, err
	}

	c.mu.Lock()
	c.entries[key] = newEntry(release)
	if err := c.persistLocked(); err != nil {
		slog.Warn("failed to persist release cache", "component", component.ID, "error", err)
	}
	c.mu.Unlock()
	slog.Debug("release cache updated", "component", component.ID, "tag", release.TagName)
	return release, nil
}

// GetReleaseByTag returns a cached release by tag when present, otherwise
// resolves it from the wrapped repository and persists the result. Pinned
// releases are cached without TTL expiry since the tag content is immutable.
func (c *ReleaseCache) GetReleaseByTag(ctx context.Context, component entity.Component, source entity.ComponentSource, tag string) (result entity.Release, resultErr error) {
	ctx, endSpan := port.BeginSpan(ctx, "op_release_cache", false)
	defer func() { endSpan(resultErr) }()
	key := cacheKey(component, source) + "@" + tag
	c.mu.Lock()
	c.loadOnceLocked()
	if e, ok := c.entries[key]; ok {
		c.mu.Unlock()
		slog.Debug("release cache hit (by tag)", "component", component.ID, "tag", tag)
		_, hit := port.BeginSpan(ctx, "op_release_cache_hit", false)
		hit(nil)
		return e.toRelease(), nil
	}
	c.mu.Unlock()

	release, err := c.inner.GetReleaseByTag(ctx, component, source, tag)
	if err != nil {
		return entity.Release{}, err
	}

	c.mu.Lock()
	c.entries[key] = newEntry(release)
	if err := c.persistLocked(); err != nil {
		slog.Warn("failed to persist release cache", "component", component.ID, "error", err)
	}
	c.mu.Unlock()
	slog.Debug("release cache updated (by tag)", "component", component.ID, "tag", release.TagName)
	return release, nil
}

// cacheKey derives a stable cache key for a component+source pair so
// multi-source components (e.g. linux vs win32 builds) do not collide.
func cacheKey(component entity.Component, source entity.ComponentSource) string {
	if source.BuildSeries != "" {
		key := component.QualifiedID() + "|" + source.URL + "|build-series|" + source.BuildSeries
		for _, other := range component.Sources {
			if other.URL == source.URL && other.BuildSeries == source.BuildSeries {
				key += "|" + other.AssetPattern
			}
		}
		return key
	}
	if source.URL != "" {
		return component.ID + "|" + source.URL
	}
	return component.ID
}

// loadOnceLocked reads the cache file into memory on first use. Corrupt or
// version-mismatched files are ignored and treated as an empty cache.
func (c *ReleaseCache) loadOnceLocked() {
	if c.loaded {
		return
	}
	c.loaded = true
	if c.path == "" {
		return
	}

	data, err := os.ReadFile(c.path)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("failed to read release cache", "path", c.path, "error", err)
		}
		return
	}

	var f cacheFile
	if err := json.Unmarshal(data, &f); err != nil {
		slog.Warn("ignoring malformed release cache", "path", c.path, "error", err)
		return
	}
	if f.Version != cacheVersion {
		slog.Debug("release cache version mismatch, ignoring", "version", f.Version)
		return
	}
	if f.Releases != nil {
		c.entries = f.Releases
	}
	slog.Debug("release cache loaded", "path", c.path, "entries", len(c.entries))
}

// stale returns an expired cache entry, if any, for a component.
func (c *ReleaseCache) stale(componentID string) (entity.Release, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.entries[componentID]
	if !ok {
		return entity.Release{}, false
	}
	return e.toRelease(), true
}

// persistLocked writes the whole cache atomically (tmp file + rename).
func (c *ReleaseCache) persistLocked() error {
	if c.path == "" {
		return nil
	}

	data, err := json.MarshalIndent(cacheFile{Version: cacheVersion, Releases: c.entries}, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal cache: %w", err)
	}

	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write cache file: %w", err)
	}
	if err := os.Rename(tmp, c.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename cache file: %w", err)
	}
	return nil
}

func newEntry(r entity.Release) cacheEntry {
	return cacheEntry{FetchedAt: time.Now(), TagName: r.TagName, Assets: r.Assets}
}

func (e cacheEntry) toRelease() entity.Release {
	return entity.Release{TagName: e.TagName, Assets: e.Assets}
}

// PathFor returns a writable path for the named cache file: next to the
// executable first, then in the user cache dir. It is shared by the release
// cache and the remote catalog cache.
func PathFor(fileName string) (string, bool) {
	if dir := executableDir(); dir != "" {
		if p, ok := probeWritable(filepath.Join(dir, fileName)); ok {
			return p, true
		}
		slog.Warn("cache dir next to binary is not writable; falling back to user cache dir")
	}

	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		return "", false
	}
	dir := filepath.Join(base, "rehlds-downloader")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", false
	}
	return filepath.Join(dir, fileName), true
}

func executableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

// probeWritable confirms the parent directory of path accepts file creation
// by creating and removing a probe file, returning the path on success.
func probeWritable(path string) (string, bool) {
	f, err := os.CreateTemp(filepath.Dir(path), ".cache-probe-*")
	if err != nil {
		return "", false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return path, true
}

var _ port.ReleaseRepository = (*ReleaseCache)(nil)
