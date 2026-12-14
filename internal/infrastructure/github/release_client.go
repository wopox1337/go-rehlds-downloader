package github

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

const defaultBaseURL = "https://api.github.com"

// Kind is the source kind resolved by this provider.
const Kind entity.SourceKind = "github"

// Client implements port.ReleaseProvider for GitHub Releases API.
type Client struct {
	httpClient *http.Client
	baseURL    string
	token      string
}

// Kind returns the source kind handled by this provider.
func (c *Client) Kind() entity.SourceKind { return Kind }

// NewClient creates a GitHub release API client.
func NewClient(token string) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 60 * time.Second},
		baseURL:    defaultBaseURL,
		token:      token,
	}
}

type releaseResponse struct {
	TagName string          `json:"tag_name"`
	Draft   bool            `json:"draft"`
	Assets  []assetResponse `json:"assets"`
}

type assetResponse struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// GetLatestRelease fetches the latest non-draft release for a component
// repository inferred from the source URL (e.g. https://github.com/owner/repo).
func (c *Client) GetLatestRelease(ctx context.Context, component entity.Component, source entity.ComponentSource) (result entity.Release, resultErr error) {
	ctx, endSpan := port.BeginSpan(ctx, "op_github_latest", false)
	defer func() { endSpan(resultErr) }()
	repo, ok := RepoFromURL(source.URL)
	if !ok {
		return entity.Release{}, fmt.Errorf("source %s is not a GitHub repository URL", source.URL)
	}
	if source.BuildSeries != "" {
		return c.getBuildSeriesRelease(ctx, repo, component, source)
	}
	url := fmt.Sprintf("%s/repos/%s/releases/latest", c.baseURL, repo)
	slog.Debug("fetching latest release", "component", component.ID, "repo", repo)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return entity.Release{}, fmt.Errorf("create request: %w", err)
	}
	c.setHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		slog.Error("github api request failed", "component", component.ID, "error", err)
		return entity.Release{}, fmt.Errorf("fetch release for %s: %w", component.Name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("github api non-200 response", "component", component.ID, "status", resp.Status)
		if rlErr := rateLimitError(resp); rlErr != nil {
			slog.Error("github api rate limit exceeded", "component", component.ID)
			return entity.Release{}, fmt.Errorf("fetch release for %s: %w", component.Name, rlErr)
		}
		return entity.Release{}, fmt.Errorf("fetch release for %s: GitHub API returned %s", component.Name, resp.Status)
	}

	var payload releaseResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		slog.Error("failed to decode github response", "component", component.ID, "error", err)
		return entity.Release{}, fmt.Errorf("decode release for %s: %w", component.Name, err)
	}

	release := entity.Release{TagName: payload.TagName}
	for _, a := range payload.Assets {
		release.Assets = append(release.Assets, entity.Asset{
			Name:               a.Name,
			Size:               a.Size,
			Digest:             a.Digest,
			BrowserDownloadURL: a.BrowserDownloadURL,
		})
	}

	slog.Info("latest release resolved",
		"component", component.ID,
		"tag", release.TagName,
		"assets", len(release.Assets),
	)
	return release, nil
}

// GetReleaseByTag fetches a specific release by its tag name.
func (c *Client) GetReleaseByTag(ctx context.Context, component entity.Component, source entity.ComponentSource, tag string) (result entity.Release, resultErr error) {
	ctx, endSpan := port.BeginSpan(ctx, "op_github_pinned", false)
	defer func() { endSpan(resultErr) }()
	repo, ok := RepoFromURL(source.URL)
	if !ok {
		return entity.Release{}, fmt.Errorf("source %s is not a GitHub repository URL", source.URL)
	}
	url := fmt.Sprintf("%s/repos/%s/releases/tags/%s", c.baseURL, repo, tag)
	slog.Debug("fetching release by tag", "component", component.ID, "repo", repo, "tag", tag)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return entity.Release{}, fmt.Errorf("create request: %w", err)
	}
	c.setHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		slog.Error("github api request failed", "component", component.ID, "tag", tag, "error", err)
		return entity.Release{}, fmt.Errorf("fetch release %s for %s: %w", tag, component.Name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("github api non-200 response", "component", component.ID, "tag", tag, "status", resp.Status)
		if rlErr := rateLimitError(resp); rlErr != nil {
			slog.Error("github api rate limit exceeded", "component", component.ID)
			return entity.Release{}, fmt.Errorf("fetch release %s for %s: %w", tag, component.Name, rlErr)
		}
		return entity.Release{}, fmt.Errorf("fetch release %s for %s: GitHub API returned %s", tag, component.Name, resp.Status)
	}

	var payload releaseResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		slog.Error("failed to decode github response", "component", component.ID, "tag", tag, "error", err)
		return entity.Release{}, fmt.Errorf("decode release %s for %s: %w", tag, component.Name, err)
	}

	release := entity.Release{TagName: payload.TagName}
	for _, a := range payload.Assets {
		release.Assets = append(release.Assets, entity.Asset{
			Name:               a.Name,
			Size:               a.Size,
			Digest:             a.Digest,
			BrowserDownloadURL: a.BrowserDownloadURL,
		})
	}

	slog.Info("release resolved by tag",
		"component", component.ID,
		"tag", release.TagName,
		"assets", len(release.Assets),
	)
	return release, nil
}

func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "rehlds-downloader")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(c.token))
	}
}

// rateLimitError returns an actionable error when the response carries a
// primary API rate limit (HTTP 403 with X-RateLimit-Remaining: 0), otherwise
// nil.
func rateLimitError(resp *http.Response) error {
	if resp.Header.Get("X-RateLimit-Remaining") != "0" {
		return nil
	}

	msg := "GitHub API rate limit exceeded (60 req/h unauthenticated)"
	if resetAt, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && resetAt > 0 {
		msg += fmt.Sprintf("; resets at %s", time.Unix(resetAt, 0).Local().Format(time.RFC1123))
	}
	msg += ": set GITHUB_TOKEN for a higher limit or retry later"
	return fmt.Errorf("%s", msg)
}

// RepoFromURL extracts the owner/repo pair from a GitHub repository URL.
// It returns false when the URL does not point at github.com (or a
// github.com subdomain, e.g. a GitHub Enterprise host).
func RepoFromURL(rawURL string) (string, bool) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", false
	}
	h := strings.ToLower(u.Host)
	if h = strings.TrimSuffix(h, ":"); h != "github.com" && !strings.HasSuffix(h, ".github.com") {
		return "", false
	}
	p := strings.Trim(u.Path, "/")
	parts := strings.Split(p, "/")
	if len(parts) < 2 {
		return "", false
	}
	return parts[0] + "/" + parts[1], true
}

// IsGitHubURL reports whether the URL points at a GitHub repository.
func IsGitHubURL(rawURL string) bool {
	_, ok := RepoFromURL(rawURL)
	return ok
}

var _ port.ReleaseRepository = (*Client)(nil)
var _ port.ReleaseProvider = (*Client)(nil)
