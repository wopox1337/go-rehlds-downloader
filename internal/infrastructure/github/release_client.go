package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

const defaultBaseURL = "https://api.github.com"

// Client implements port.ReleaseRepository against GitHub Releases API.
type Client struct {
	httpClient *http.Client
	baseURL    string
	token      string
}

// NewClient creates a GitHub release API client.
func NewClient(token string) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 60 * time.Second},
		baseURL:    defaultBaseURL,
		token:      token,
	}
}

type releaseResponse struct {
	TagName string         `json:"tag_name"`
	Assets  []assetResponse `json:"assets"`
}

type assetResponse struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// GetLatestRelease fetches the latest non-draft release for a component repository.
func (c *Client) GetLatestRelease(ctx context.Context, component entity.Component) (entity.Release, error) {
	url := fmt.Sprintf("%s/repos/%s/releases/latest", c.baseURL, component.GitHubRepo)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return entity.Release{}, fmt.Errorf("create request: %w", err)
	}
	c.setHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return entity.Release{}, fmt.Errorf("fetch release for %s: %w", component.Name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return entity.Release{}, fmt.Errorf("fetch release for %s: GitHub API returned %s", component.Name, resp.Status)
	}

	var payload releaseResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return entity.Release{}, fmt.Errorf("decode release for %s: %w", component.Name, err)
	}

	release := entity.Release{TagName: payload.TagName}
	for _, a := range payload.Assets {
		release.Assets = append(release.Assets, entity.Asset{
			Name:               a.Name,
			Size:               a.Size,
			BrowserDownloadURL: a.BrowserDownloadURL,
		})
	}

	return release, nil
}

func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "rehlds-downloader")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(c.token))
	}
}

var _ port.ReleaseRepository = (*Client)(nil)
