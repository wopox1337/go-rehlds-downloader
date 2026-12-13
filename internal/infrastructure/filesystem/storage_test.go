package filesystem

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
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
	path, err := storage.DownloadAsset(context.Background(), t.TempDir(), "test", testAsset(srv.URL), "test", nil)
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
	_, err := storage.DownloadAsset(context.Background(), t.TempDir(), "test", testAsset(srv.URL), "test", nil)
	if err != nil {
		t.Fatalf("DownloadAsset: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 2*time.Second {
		t.Fatalf("throttled download finished too fast: %v", elapsed)
	}
}

func TestStorageSkipsAlreadyDownloadedFile(t *testing.T) {
	dir := t.TempDir()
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
	savedPath, err := storage.DownloadAsset(context.Background(), dir, "test", testAsset(srv.URL), "test", nil)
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

func TestStorageSkipsUnknownSizeAssetAlreadyDownloaded(t *testing.T) {
	dir := t.TempDir()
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

	asset := testAsset(srv.URL)
	asset.Size = 0 // direct sources expose no known size

	storage := NewStorage(0)
	savedPath, err := storage.DownloadAsset(context.Background(), dir, "test", asset, "test", nil)
	if err != nil {
		t.Fatalf("DownloadAsset: %v", err)
	}
	if savedPath != path {
		t.Fatalf("expected savedPath %q, got %q", path, savedPath)
	}
	if called != 0 {
		t.Fatalf("download request was made when non-empty file already existed")
	}
}

func TestStorageReDownloadsEmptyFileWithUnknownSize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.zip")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatalf("write empty file: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "48")
		_, _ = w.Write([]byte(testPayload))
	}))
	defer srv.Close()

	asset := testAsset(srv.URL)
	asset.Size = 0

	storage := NewStorage(0)
	savedPath, err := storage.DownloadAsset(context.Background(), dir, "test", asset, "test", nil)
	if err != nil {
		t.Fatalf("DownloadAsset: %v", err)
	}
	if savedPath != path {
		t.Fatalf("expected savedPath %q, got %q", path, savedPath)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if string(got) != testPayload {
		t.Fatalf("empty local copy must be replaced by download, got %q", got)
	}
}

func TestStorageRemovesPartFileAfterCancellation(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1024")
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-started
		cancel()
	}()

	dir := t.TempDir()
	_, err := NewStorage(0).DownloadAsset(ctx, dir, "test", testAsset(srv.URL), "test", nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("DownloadAsset error = %v, want context cancellation", err)
	}
	if matches, err := filepath.Glob(filepath.Join(dir, "*.part")); err != nil || len(matches) != 0 {
		t.Errorf("part files = %v, glob error = %v", matches, err)
	}
}

func testAsset(baseURL string) entity.Asset {
	return entity.Asset{
		Name:               "test.zip",
		BrowserDownloadURL: baseURL,
		Size:               int64(len(testPayload)),
	}
}

func TestStorageVerifiesSHA256BeforeReturningAsset(t *testing.T) {
	const incorrect = "ffffffffffffffffffffffffffffffffffffffffffffffff"
	for _, tc := range []struct {
		name, cached, body, digest, failure string
		requests                            int32
	}{
		{name: "verified_download", body: testPayload, requests: 1},
		{name: "verified_cache", cached: testPayload, requests: 0},
		{name: "same_size_cache_replaced", cached: incorrect, body: testPayload, requests: 1},
		{name: "bad_download_preserves_existing_file", cached: incorrect, body: incorrect, failure: "SHA-256 mismatch", requests: 1},
		{name: "short_download", body: "short", failure: "unexpected download size", requests: 1},
		{name: "malformed_digest", digest: "sha256:invalid", failure: "invalid or unsupported", requests: 0},
		{name: "unsupported_digest", digest: "sha512:abcd", failure: "invalid or unsupported", requests: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			asset := testAsset(server.URL)
			asset.Digest = tc.digest
			if asset.Digest == "" {
				asset.Digest = fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(testPayload)))
			}
			path := filepath.Join(dir, asset.Name)
			if tc.cached != "" {
				if err := os.WriteFile(path, []byte(tc.cached), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			got, err := NewStorage(0).DownloadAsset(context.Background(), dir, "test", asset, "test", nil)
			if tc.failure == "" {
				if err != nil || got != path {
					t.Fatalf("DownloadAsset = %q, %v; want %q", got, err, path)
				}
				data, err := os.ReadFile(path)
				if err != nil || string(data) != testPayload {
					t.Fatalf("verified file = %q, %v", data, err)
				}
			} else {
				if got != "" || err == nil || !strings.Contains(err.Error(), tc.failure) {
					t.Fatalf("DownloadAsset = %q, %v; want %q error", got, err, tc.failure)
				}
				data, err := os.ReadFile(path)
				if tc.cached == "" && !os.IsNotExist(err) || tc.cached != "" && (err != nil || string(data) != tc.cached) {
					t.Fatalf("failure changed final file: %q, %v", data, err)
				}
			}
			if n := requests.Load(); n != tc.requests {
				t.Errorf("requests = %d, want %d", n, tc.requests)
			}
			if matches, err := filepath.Glob(filepath.Join(dir, "*.part")); err != nil || len(matches) != 0 {
				t.Errorf("staged files = %v, %v", matches, err)
			}
		})
	}
}
