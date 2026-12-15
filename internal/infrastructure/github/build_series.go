package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

const buildSeriesPageSize = 100

func (c *Client) getBuildSeriesRelease(ctx context.Context, repo string, component entity.Component, source entity.ComponentSource) (entity.Release, error) {
	patterns := []string{source.AssetPattern}
	for _, other := range component.Sources {
		if other.Kind == Kind && other.URL == source.URL && other.BuildSeries == source.BuildSeries && other.AssetPattern != source.AssetPattern {
			patterns = append(patterns, other.AssetPattern)
		}
	}

	prefix := source.BuildSeries + "."
	var best entity.Release
	var bestBuild uint64
	for page := 1; ; page++ {
		candidates, err := c.listBuildReleases(ctx, repo, page)
		if err != nil {
			return entity.Release{}, err
		}
		for _, candidate := range candidates {
			build, ok := strings.CutPrefix(candidate.TagName, prefix)
			if candidate.Draft || !ok || build == "" || strings.IndexFunc(build, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
				continue
			}
			n, err := strconv.ParseUint(build, 10, 64)
			if err != nil || (best.TagName != "" && n <= bestBuild) {
				continue
			}

			release := entity.Release{TagName: candidate.TagName}
			for _, pattern := range patterns {
				if strings.Count(pattern, "*") != 1 {
					return entity.Release{}, fmt.Errorf("build series asset pattern must have one wildcard: %q", pattern)
				}
				name := strings.Replace(pattern, "*", build, 1)
				for _, asset := range candidate.Assets {
					if asset.Name == name && asset.BrowserDownloadURL != "" && asset.Size > 0 {
						release.Assets = append(release.Assets, entity.Asset{Name: asset.Name, Size: asset.Size, Digest: asset.Digest, BrowserDownloadURL: asset.BrowserDownloadURL})
						break
					}
				}
			}
			if len(release.Assets) == len(patterns) {
				best, bestBuild = release, n
			}
		}
		if len(candidates) < buildSeriesPageSize {
			break
		}
	}
	if best.TagName == "" {
		return entity.Release{}, fmt.Errorf("no complete GitHub release for %s build series %s in %s", component.Name, source.BuildSeries, repo)
	}
	return best, nil
}

func (c *Client) listBuildReleases(ctx context.Context, repo string, page int) ([]releaseResponse, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/releases?per_page=%d&page=%d", c.baseURL, repo, buildSeriesPageSize, page)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	c.setHeaders(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(transientGitHubAPI(err), entity.ErrGitHubTransient) {
			return nil, fmt.Errorf("%w for %s; retry later", entity.ErrGitHubTransient, repo)
		}
		return nil, fmt.Errorf("could not connect to GitHub API for %s; retry or check network access", repo)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if err := rateLimitError(resp); err != nil {
			return nil, fmt.Errorf("list releases for %s: %w", repo, err)
		}
		if resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode >= 500 {
			return nil, fmt.Errorf("%w for %s (HTTP %d); retry later", entity.ErrGitHubTransient, repo, resp.StatusCode)
		}
		return nil, fmt.Errorf("list releases for %s: GitHub API returned HTTP %d", repo, resp.StatusCode)
	}
	var releases []releaseResponse
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(transientGitHubAPI(err), entity.ErrGitHubTransient) {
			return nil, fmt.Errorf("%w for %s; retry later", entity.ErrGitHubTransient, repo)
		}
		return nil, fmt.Errorf("GitHub API returned invalid release data for %s", repo)
	}
	return releases, nil
}
