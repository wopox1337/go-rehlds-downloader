package filesystem

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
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
	path, err := storage.DownloadAsset(context.Background(), testComponent(t), testAsset(srv.URL), "test", nil)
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
	_, err := storage.DownloadAsset(context.Background(), testComponent(t), testAsset(srv.URL), "test", nil)
	if err != nil {
		t.Fatalf("DownloadAsset: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 2*time.Second {
		t.Fatalf("throttled download finished too fast: %v", elapsed)
	}
}

func TestStorageSkipsAlreadyDownloadedFile(t *testing.T) {
	dir := t.TempDir()
	component := testComponent(t)
	component.DownloadPath = dir

	path := filepath.Join(dir, "test.zip")
	if err := os.WriteFile(path, []byte(testPayload), 0o644); err != nil {
		t.Fatalf("write existing file: %v", err)
	}

	called := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	storage := NewStorage(0)
	savedPath, err := storage.DownloadAsset(context.Background(), component, testAsset(srv.URL), "test", nil)
	if err != nil {
		t.Fatalf("DownloadAsset: %v", err)
	}
	if savedPath != path {
		t.Fatalf("expected savedPath %q, got %q", path, savedPath)
	}
	if called != 0 {
		t.Fatalf("download request was made when file already existed")
	}
}

func testComponent(t *testing.T) entity.Component {
	t.Helper()
	return entity.Component{
		ID:           "test",
		Name:         "Test",
		Sources:      []entity.ComponentSource{{URL: "https://github.com/owner/repo"}},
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
