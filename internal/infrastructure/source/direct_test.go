package source

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestDirectClientInfersAssetSizeFromHEAD(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("expected HEAD probe, got %s", r.Method)
		}
		w.Header().Set("Content-Length", "48")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := NewDirectClient()
	release, err := client.GetLatestRelease(context.Background(), entity.Component{ID: "test"}, entity.ComponentSource{
		Kind: DirectKind,
		URL:  srv.URL + "/archive.zip",
	})
	if err != nil {
		t.Fatalf("GetLatestRelease: %v", err)
	}
	if len(release.Assets) != 1 {
		t.Fatalf("expected a single asset, got %d", len(release.Assets))
	}
	asset := release.Assets[0]
	if asset.Name != "archive.zip" {
		t.Errorf("asset name = %q, want %q", asset.Name, "archive.zip")
	}
	if asset.Size != 48 {
		t.Errorf("asset size = %d, want 48 (from Content-Length)", asset.Size)
	}
	if asset.BrowserDownloadURL != srv.URL+"/archive.zip" {
		t.Errorf("unexpected download URL %q", asset.BrowserDownloadURL)
	}
}

func TestDirectClientKeepsUnknownSizeWhenHEADHasNoLength(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := NewDirectClient()
	release, err := client.GetLatestRelease(context.Background(), entity.Component{ID: "test"}, entity.ComponentSource{
		Kind: DirectKind,
		URL:  srv.URL + "/archive.zip",
	})
	if err != nil {
		t.Fatalf("GetLatestRelease: %v", err)
	}
	if got := release.Assets[0].Size; got != 0 {
		t.Errorf("asset size = %d, want 0 when Content-Length is unknown", got)
	}
}

func TestDirectClientGetReleaseByTagIsUnsupported(t *testing.T) {
	client := NewDirectClient()
	if _, err := client.GetReleaseByTag(context.Background(), entity.Component{ID: "test"}, entity.ComponentSource{}, "v1"); err == nil {
		t.Fatal("expected an error for tag lookup on a direct source")
	}
}
