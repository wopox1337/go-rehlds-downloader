package github

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

const (
	goldSrcRepository = "https://github.com/hlds-run/goldsrc-builds"
	layerManifest     = "goldsrc-components-v1.json"
	maxManifestSize   = 1 << 20
	maxLayerSize      = 2 << 30
)

type serverBaseCatalog struct {
	releases port.ReleaseRepository
	http     *http.Client
}

// NewServerBaseCatalog reads only the GoldSrc Builds modular release for the explicit branch.
func NewServerBaseCatalog(releases port.ReleaseRepository) port.ServerBaseCatalog {
	return &serverBaseCatalog{releases: releases, http: &http.Client{Timeout: 45 * time.Second}}
}

type layerIndex struct {
	Version  int          `json:"schema_version"`
	Branch   string       `json:"branch"`
	Packages []layerEntry `json:"packages"`
	Games    []layerGame  `json:"games"`
}

type layerGame struct {
	ID         string   `json:"id"`
	Components []string `json:"components"`
}

type layerEntry struct {
	ID       string   `json:"id"`
	OS       string   `json:"os"`
	Arch     string   `json:"arch"`
	Asset    string   `json:"asset"`
	Size     int64    `json:"size"`
	SHA256   string   `json:"sha256"`
	Requires []string `json:"requires"`
}

func (c *serverBaseCatalog) Layers(ctx context.Context, branch string, target entity.Target) ([]entity.Artifact, error) {
	if branch != "public" && branch != "steam_legacy" {
		return nil, fmt.Errorf("unknown GoldSrc modular branch %q", branch)
	}
	tag := "components-" + branch
	src := entity.ComponentSource{URL: goldSrcRepository, Kind: Kind, OS: target.Platform}
	release, err := c.releases.GetReleaseByTag(ctx, entity.Component{ID: "hlds", Name: "GoldSrc components"}, src, tag)
	if err != nil {
		return nil, fmt.Errorf("resolve GoldSrc modular release %s: %w", tag, err)
	}
	if release.TagName != tag {
		return nil, fmt.Errorf("unexpected GoldSrc modular release %q, want %q", release.TagName, tag)
	}
	assets := make(map[string]entity.Asset, len(release.Assets))
	for _, asset := range release.Assets {
		if _, exists := assets[asset.Name]; exists {
			return nil, fmt.Errorf("duplicate asset %s in %s", asset.Name, tag)
		}
		assets[asset.Name] = asset
	}
	index := assets[layerManifest]
	if err := validateLayerAsset(index, tag, layerManifest, maxManifestSize); err != nil {
		return nil, err
	}
	data, err := c.fetchManifest(ctx, index)
	if err != nil {
		return nil, err
	}
	var manifest layerIndex
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&manifest); err != nil {
		return nil, fmt.Errorf("decode GoldSrc component manifest: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing data in GoldSrc component manifest")
	}
	return planLayers(manifest, branch, target, assets)
}

func (c *serverBaseCatalog) fetchManifest(ctx context.Context, asset entity.Asset) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.BrowserDownloadURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch GoldSrc manifest: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch GoldSrc manifest: HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, asset.Size+1))
	if err != nil {
		return nil, fmt.Errorf("read GoldSrc manifest: %w", err)
	}
	if int64(len(body)) != asset.Size || fmt.Sprintf("sha256:%x", sha256.Sum256(body)) != asset.Digest {
		return nil, fmt.Errorf("GoldSrc manifest size or SHA-256 does not match the release")
	}
	return body, nil
}

func validateLayerAsset(a entity.Asset, tag, name string, maxSize int64) error {
	if a.Name != name || a.BrowserDownloadURL != goldSrcRepository+"/releases/download/"+tag+"/"+name ||
		a.Size <= 0 || a.Size > maxSize || !strings.HasPrefix(a.Digest, "sha256:") || !validLayerDigest(strings.TrimPrefix(a.Digest, "sha256:")) {
		return fmt.Errorf("GoldSrc modular asset %q is missing or has invalid size, URL or SHA-256 in release %s", name, tag)
	}
	return nil
}

func validLayerDigest(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size && strings.ToLower(s) == s
}

func planLayers(manifest layerIndex, branch string, target entity.Target, assets map[string]entity.Asset) ([]entity.Artifact, error) {
	if manifest.Version != 1 || manifest.Branch != branch {
		return nil, fmt.Errorf("GoldSrc component manifest has an unsupported schema or branch")
	}
	var platform string
	switch target.Platform {
	case entity.OSLinux:
		platform = "linux"
	case entity.OSWin32:
		platform = "windows"
	default:
		return nil, fmt.Errorf("the GoldSrc base requires Linux or Windows")
	}
	expected := []string{"runtime", "engine", "base"}
	switch target.Game.ID {
	case "valve":
	case "czero":
		expected = append(expected, "cstrike", "czero")
	case "cstrike", "dod", "tfc", "dmc", "ricochet", "gearbox":
		expected = append(expected, target.Game.ID)
	default:
		return nil, fmt.Errorf("game %q is not supported by GoldSrc Builds", target.Game.ID)
	}
	found := false
	for _, game := range manifest.Games {
		if game.ID != target.Game.ID {
			continue
		}
		if found || !slices.Equal(game.Components, expected) {
			return nil, fmt.Errorf("invalid GoldSrc component order for %q", game.ID)
		}
		found = true
	}
	if !found {
		return nil, fmt.Errorf("missing GoldSrc game %q in component manifest", target.Game.ID)
	}

	packages := make(map[string]layerEntry)
	for _, entry := range manifest.Packages {
		if entry.OS != platform || entry.Arch != "x86" {
			continue
		}
		if _, exists := packages[entry.ID]; exists {
			return nil, fmt.Errorf("duplicate GoldSrc component %q for %s", entry.ID, platform)
		}
		packages[entry.ID] = entry
	}
	results := make([]entity.Artifact, 0, len(expected))
	installed := make(map[string]bool)
	for _, id := range expected {
		entry, ok := packages[id]
		if !ok {
			return nil, fmt.Errorf("GoldSrc component %q for %s/x86 is unavailable in %s", id, platform, branch)
		}
		for _, dep := range entry.Requires {
			if !installed[dep] {
				return nil, fmt.Errorf("GoldSrc component %q requires %q before it", id, dep)
			}
		}
		suffix := ""
		if branch == "steam_legacy" {
			suffix = "-steam_legacy"
		}
		name := fmt.Sprintf("goldsrc-component-%s-%s-x86%s.tar.xz", id, platform, suffix)
		a := assets[name]
		if err := validateLayerAsset(a, "components-"+branch, name, maxLayerSize); err != nil {
			return nil, err
		}
		if entry.Asset != name || a.Size != entry.Size || a.Digest != "sha256:"+entry.SHA256 {
			return nil, fmt.Errorf("GoldSrc component %q does not match its release asset", id)
		}
		results = append(results, entity.Artifact{
			Source: entity.ComponentSource{URL: goldSrcRepository, Kind: Kind, OS: target.Platform, Variant: id},
			Name:   name, URL: a.BrowserDownloadURL, Size: a.Size, Digest: a.Digest, Version: branch, OS: target.Platform,
		})
		installed[id] = true
	}
	return results, nil
}
