package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestRateLimitError(t *testing.T) {
	t.Run("hit rate limit", func(t *testing.T) {
		resp := &http.Response{StatusCode: 403, Header: http.Header{}}
		resp.Header.Set("X-RateLimit-Remaining", "0")
		resp.Header.Set("X-RateLimit-Reset", "1000000000")

		err := rateLimitError(resp)
		if err == nil {
			t.Fatal("rateLimitError = nil, want error")
		}
		if !strings.Contains(err.Error(), "rate limit exceeded") {
			t.Errorf("error missing hint: %q", err)
		}
		if !strings.Contains(err.Error(), "GITHUB_TOKEN") {
			t.Errorf("error missing GITHUB_TOKEN hint: %q", err)
		}
	})

	t.Run("quota left", func(t *testing.T) {
		resp := &http.Response{Header: http.Header{}}
		resp.Header.Set("X-RateLimit-Remaining", "42")
		if err := rateLimitError(resp); err != nil {
			t.Errorf("rateLimitError = %v, want nil", err)
		}
	})

	t.Run("no rate limit headers", func(t *testing.T) {
		if err := rateLimitError(&http.Response{Header: http.Header{}}); err != nil {
			t.Errorf("rateLimitError = %v, want nil", err)
		}
	})
}

func TestClientGetLatestReleaseContract(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/repos/example/component/releases/latest" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.Header.Get("Accept"); got != "application/vnd.github+json" {
			t.Errorf("Accept = %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer token" {
			t.Errorf("Authorization = %q", got)
		}
		_ = json.NewEncoder(w).Encode(releaseResponse{
			TagName: "v1.2.3",
			Assets:  []assetResponse{{Name: "component.zip", Size: 42, Digest: "sha256:example", BrowserDownloadURL: "https://downloads.example/component.zip"}},
		})
	}))
	defer srv.Close()

	client := &Client{httpClient: srv.Client(), baseURL: srv.URL, token: " token "}
	release, err := client.GetLatestRelease(context.Background(), entity.Component{ID: "component", Name: "Component"}, entity.ComponentSource{URL: "https://github.com/example/component"})
	if err != nil {
		t.Fatalf("GetLatestRelease: %v", err)
	}
	if release.TagName != "v1.2.3" || len(release.Assets) != 1 {
		t.Fatalf("release = %+v", release)
	}
	asset := release.Assets[0]
	if asset.Digest != "sha256:example" {
		t.Fatalf("digest was not carried from GitHub: %q", asset.Digest)
	}
	if asset.Name != "component.zip" || asset.Size != 42 || asset.BrowserDownloadURL != "https://downloads.example/component.zip" {
		t.Errorf("asset = %+v", asset)
	}
}

func TestClientGetReleaseByTagRateLimit(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/example/component/releases/tags/v1.2.3" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	client := &Client{httpClient: srv.Client(), baseURL: srv.URL}
	_, err := client.GetReleaseByTag(context.Background(), entity.Component{ID: "component", Name: "Component"}, entity.ComponentSource{URL: "https://github.com/example/component"}, "v1.2.3")
	if err == nil || !strings.Contains(err.Error(), "rate limit exceeded") {
		t.Fatalf("GetReleaseByTag error = %v, want rate-limit error", err)
	}
}
