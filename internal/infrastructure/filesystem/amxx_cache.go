package filesystem

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// AMXXCache uses a separate private, bounded cache: one verified bundle per
// built-in platform/variant combination. It never writes to the install tree.
type AMXXCache struct {
	dir string
	mu  sync.Mutex
}

func NewAMXXCache() port.VerifiedAMXXCache {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil
	}
	return &AMXXCache{dir: filepath.Join(dir, "rehlds-downloader", "official-amxx-v1")}
}

func cacheBundleKey(artifacts []entity.Artifact) (string, error) {
	if len(artifacts) == 0 || len(artifacts) > 4 {
		return "", fmt.Errorf("empty or oversized AMX Mod X archive bundle")
	}
	tag := artifacts[0].Version
	sources := make([]entity.ComponentSource, 0, len(artifacts))
	for _, a := range artifacts {
		if a.Version != tag || !entity.VerifyAMXXArtifact(a, true) {
			return "", fmt.Errorf("invalid official AMX Mod X bundle metadata")
		}
		sources = append(sources, a.Source)
	}
	return cacheSourceKey(sources)
}

func cacheSourceKey(sources []entity.ComponentSource) (string, error) {
	var keys []string
	for _, s := range sources {
		if s.OS != entity.OSLinux && s.OS != entity.OSWin32 || s.Variant != "base" && s.Variant != "cstrike" {
			return "", fmt.Errorf("invalid AMX Mod X cache source")
		}
		key := s.Label()
		if slices.Contains(keys, key) {
			return "", fmt.Errorf("duplicate AMX Mod X source %s", key)
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return "", fmt.Errorf("no AMX Mod X cache sources")
	}
	slices.Sort(keys)
	return strings.ReplaceAll(strings.Join(keys, "_"), ":", "-"), nil
}

// Latest finds the independent, last-verified bundle index for this source
// cohort, even if a newer metadata-only preview has not installed anything.
func (c *AMXXCache) Latest(ctx context.Context, sources []entity.ComponentSource) ([]entity.Artifact, error) {
	slot, err := cacheSourceKey(sources)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	path := filepath.Join(c.dir, slot, "index.json")
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if age := time.Since(fi.ModTime()); !fi.Mode().IsRegular() || fi.Size() <= 0 || fi.Size() > 16<<10 || age < 0 || age > entity.VerifiedAMXXLifetime {
		return nil, fmt.Errorf("missing or expired verified AMX Mod X index")
	}
	in, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var items []entity.Artifact
	if err := json.NewDecoder(io.LimitReader(in, 16<<10)).Decode(&items); err != nil {
		return nil, err
	}
	actual, err := cacheBundleKey(items)
	if err != nil || actual != slot {
		return nil, fmt.Errorf("verified AMX Mod X index does not match target")
	}
	var ordered []entity.Artifact
	for _, src := range sources {
		for _, a := range items {
			if a.Source != src {
				continue
			}
			// A plan is read-only, but must reject a damaged archive now.
			if err := copyVerifiedAMXX(ctx, a, filepath.Join(c.dir, slot, a.Name), "", true); err != nil {
				return nil, err
			}
			a.Source = src
			ordered = append(ordered, a)
			break
		}
	}
	if len(ordered) != len(sources) {
		return nil, fmt.Errorf("verified AMX Mod X index does not match source definitions")
	}
	return ordered, nil
}

func (c *AMXXCache) Remember(ctx context.Context, artifacts []entity.Artifact, paths []string) error {
	slot, err := cacheBundleKey(artifacts)
	if err != nil {
		return err
	}
	if len(paths) != len(artifacts) {
		return fmt.Errorf("incomplete AMX Mod X archive bundle")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	work, err := os.MkdirTemp(c.dir, ".save-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	for i, a := range artifacts {
		if err := copyVerifiedAMXX(ctx, a, paths[i], filepath.Join(work, a.Name), false); err != nil {
			return err
		}
	}
	metadata, err := json.Marshal(artifacts)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(work, "index.json"), metadata, 0o600); err != nil {
		return err
	}
	// A crash or racing writer can at worst discard the cache, never produce
	// a partially trusted cohort. Restore still verifies every staged file.
	dest := filepath.Join(c.dir, slot)
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	return os.Rename(work, dest)
}

func (c *AMXXCache) Restore(ctx context.Context, artifacts []entity.Artifact, preserveDir string) ([]string, func(), error) {
	slot, err := cacheBundleKey(artifacts)
	if err != nil {
		return nil, nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	work, err := os.MkdirTemp("", "amxx-verified-")
	if err != nil {
		return nil, nil, err
	}
	clean := func() { _ = os.RemoveAll(work) }
	var paths []string
	for _, a := range artifacts {
		dst := filepath.Join(work, a.Name)
		if err := copyVerifiedAMXX(ctx, a, filepath.Join(c.dir, slot, a.Name), dst, true); err != nil {
			clean()
			return nil, nil, err
		}
		paths = append(paths, dst)
	}
	if preserveDir != "" {
		if err := os.MkdirAll(preserveDir, 0o755); err != nil {
			clean()
			return nil, nil, err
		}
		save, err := os.MkdirTemp(preserveDir, ".amxx-preserve-")
		if err != nil {
			clean()
			return nil, nil, err
		}
		defer os.RemoveAll(save)
		for i, a := range artifacts {
			if err := copyVerifiedAMXX(ctx, a, paths[i], filepath.Join(save, a.Name), false); err != nil {
				clean()
				return nil, nil, err
			}
		}
		for i, a := range artifacts {
			dest := filepath.Join(preserveDir, a.Name)
			if err := os.Rename(filepath.Join(save, a.Name), dest); err != nil {
				clean()
				return nil, nil, err
			}
			paths[i] = dest
		}
	}
	return paths, clean, nil
}

func copyVerifiedAMXX(ctx context.Context, a entity.Artifact, source, dest string, checkAge bool) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != a.Size {
		return fmt.Errorf("invalid cached archive %s", a.Name)
	}
	if age := time.Since(info.ModTime()); checkAge && (age < 0 || age > entity.VerifiedAMXXLifetime) {
		return fmt.Errorf("cached archive %s has expired", a.Name)
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	hash := sha256.New()
	var target io.Writer = hash
	var output *os.File
	if dest != "" {
		output, err = os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		defer output.Close()
		target = io.MultiWriter(output, hash)
	}
	n, err := io.Copy(target, io.LimitReader(amxxContextReader{ctx, input}, a.Size+1))
	if err != nil {
		return err
	}
	if n != a.Size || fmt.Sprintf("sha256:%x", hash.Sum(nil)) != a.Digest {
		return fmt.Errorf("cached archive %s does not match the official SHA-256 or size", a.Name)
	}
	if output != nil {
		return output.Close()
	}
	return nil
}

type amxxContextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r amxxContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
