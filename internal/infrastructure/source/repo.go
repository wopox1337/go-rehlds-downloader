package source

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
	githubclient "github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/github"
)

// MultiRepo dispatches release resolution to the GitHub API client or the
// direct client depending on the source URL.
type MultiRepo struct {
	github *githubclient.Client
	// direct uses a lightweight in-process client for direct URLs
	direct *DirectClient
}

// NewMultiRepo creates a MultiRepo with the provided GitHub client.
func NewMultiRepo(github *githubclient.Client) *MultiRepo {
	return &MultiRepo{github: github, direct: &DirectClient{httpClient: &http.Client{Timeout: 60 * time.Second}}}
}

// GetLatestRelease implements port.ReleaseRepository.
func (m *MultiRepo) GetLatestRelease(ctx context.Context, component entity.Component, source entity.ComponentSource) (entity.Release, error) {
	if source.URL == "" {
		return entity.Release{}, fmt.Errorf("component %s has no source URL defined", component.ID)
	}

	if githubclient.IsGitHubURL(source.URL) {
		return m.github.GetLatestRelease(ctx, component, source)
	}
	return m.direct.GetLatestRelease(ctx, component, source)
}

// DirectClient treats a component source as a direct link to an archive and
// returns a synthetic Release with a single asset pointing to the URL.
// It does not fetch remote metadata, only verifies the URL is reachable when asked.
type DirectClient struct {
	httpClient *http.Client
}

func (d *DirectClient) GetLatestRelease(ctx context.Context, component entity.Component, source entity.ComponentSource) (entity.Release, error) {
	urlStr := source.URL
	if urlStr == "" {
		return entity.Release{}, fmt.Errorf("direct source is empty for %s", component.ID)
	}

	// perform a HEAD request to check availability (best-effort)
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, urlStr, nil)
	if err == nil {
		resp, err := d.httpClient.Do(req)
		if err == nil && resp != nil {
			resp.Body.Close()
			if resp.StatusCode >= 400 {
				slog.Warn("direct source returned non-2xx status", "component", component.ID, "status", resp.Status)
			}
		}
	}

	// try to infer filename from URL path
	name := "remote-asset"
	if u, err := url.Parse(urlStr); err == nil {
		// use path.Base to handle forward slashes in URLs
		importPath := strings.Trim(u.Path, "/")
		if importPath != "" {
			// use the last segment
			parts := strings.Split(importPath, "/")
		tName := parts[len(parts)-1]
			if tName != "" {
				name = tName
			}
		}
	}
	asset := entity.Asset{
		Name:               name,
		Size:               0,
		BrowserDownloadURL: urlStr,
	}
	slog.Info("direct asset inferred", "component", component.ID, "asset_name", name, "url", urlStr)
	return entity.Release{TagName: "direct", Assets: []entity.Asset{asset}}, nil
}

// Helper to download a URL to a local path (used by storage layer normally).
func DownloadToFile(ctx context.Context, urlStr, outPath string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = io.Copy(f, resp.Body)
	return err
}

var _ port.ReleaseRepository = (*MultiRepo)(nil)
var _ port.ReleaseRepository = (*DirectClient)(nil)
