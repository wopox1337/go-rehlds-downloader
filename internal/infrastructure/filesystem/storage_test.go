package filesystem

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

const testPayload = "0123456789abcdef0123456789abcdef0123456789abcdef" // 48 bytes

func TestStorageDownloadUnthrottled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "48")
		_, _ = w.Write([]byte(testPayload))
	}))
	defer srv.Close()

	storage := NewStorage(0)
	path, err := storage.DownloadAsset(context.Background(), testComponent(t), testAsset(srv.URL), nil)
	if err != nil {
		t.Fatalf("DownloadAsset: %v", err)
	}
	if filepath.Base(path) != "test.zip" {
		t.Fatalf("unexpected saved path %q", path)
	}
}

func TestStorageDownloadThrottled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "48")
		_, _ = w.Write([]byte(testPayload))
	}))
	defer srv.Close()

	// 24 B/s over a 48 B payload must take >= 2s.
	storage := NewStorage(24)
	start := time.Now()
	_, err := storage.DownloadAsset(context.Background(), testComponent(t), testAsset(srv.URL), nil)
	if err != nil {
		t.Fatalf("DownloadAsset: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 2*time.Second {
		t.Fatalf("throttled download finished too fast: %v", elapsed)
	}
}

func testComponent(t *testing.T) entity.Component {
	t.Helper()
	return entity.Component{
		ID:           "test",
		Name:         "Test",
		GitHubRepo:   "owner/repo",
		DownloadPath: t.TempDir(),
	}
}

func testAsset(baseURL string) entity.Asset {
	return entity.Asset{
		Name:               "test.zip",
		BrowserDownloadURL: baseURL,
		Size:               int64(len(testPayload)),
	}
}
