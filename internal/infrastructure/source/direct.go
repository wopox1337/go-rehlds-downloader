package source

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// DirectKind is the source kind resolved by the direct HTTP provider.
const DirectKind entity.SourceKind = "http"

// DirectClient treats a component source as a direct link to an archive and
// returns a synthetic Release with a single asset pointing to the URL.
// It does not fetch remote metadata, only verifies the URL is reachable when asked.
type DirectClient struct {
	httpClient *http.Client
}

// NewDirectClient creates a direct HTTP source provider.
func NewDirectClient() *DirectClient {
	return &DirectClient{httpClient: &http.Client{Timeout: 60 * time.Second}}
}

// Kind returns the source kind handled by this provider.
func (d *DirectClient) Kind() entity.SourceKind { return DirectKind }

// GetLatestRelease implements port.ReleaseRepository.
func (d *DirectClient) GetLatestRelease(ctx context.Context, component entity.Component, source entity.ComponentSource) (entity.Release, error) {
	urlStr := source.URL
	if urlStr == "" {
		return entity.Release{}, fmt.Errorf("direct source is empty for %s", component.ID)
	}

	// perform a HEAD request to check availability and learn the asset size (best-effort)
	var size int64
	if req, err := http.NewRequestWithContext(ctx, http.MethodHead, urlStr, nil); err == nil {
		_, endProbe := port.BeginSpan(ctx, "op_direct_probe", false)
		resp, err := d.httpClient.Do(req)
		if err == nil && resp != nil && resp.StatusCode >= 400 {
			endProbe(fmt.Errorf("direct metadata unavailable"))
		} else {
			endProbe(err)
		}
		if err == nil && resp != nil {
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				size = resp.ContentLength
			}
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
		BrowserDownloadURL: urlStr,
	}
	if size > 0 {
		asset.Size = size
	}
	slog.Info("direct asset inferred", "component", component.ID, "asset_name", name, "url", urlStr)
	return entity.Release{TagName: "direct", Assets: []entity.Asset{asset}}, nil
}

// GetReleaseByTag implements port.ReleaseRepository. Direct sources have no
// versioned releases — requesting a specific tag is an error because a direct
// URL cannot map a version to a different artifact.
func (d *DirectClient) GetReleaseByTag(_ context.Context, component entity.Component, _ entity.ComponentSource, tag string) (entity.Release, error) {
	return entity.Release{}, fmt.Errorf("%w: direct source %s has no versioned releases (requested tag %q)",
		entity.ErrVersionNotFound, component.ID, tag)
}

var _ port.ReleaseRepository = (*DirectClient)(nil)
var _ port.ReleaseProvider = (*DirectClient)(nil)
