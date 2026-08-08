package filesystem

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

const partSuffix = ".part"

// Storage downloads release assets to the local filesystem.
type Storage struct {
	httpClient *http.Client
}

// NewStorage creates a filesystem-backed file storage adapter.
func NewStorage() *Storage {
	return &Storage{
		httpClient: &http.Client{Timeout: 0}, // no timeout; ctx controls cancellation
	}
}

// DownloadAsset saves an asset to component.DownloadPath, using atomic rename from .part file.
func (s *Storage) DownloadAsset(
	ctx context.Context,
	component entity.Component,
	asset entity.Asset,
	reporter port.ProgressReporter,
) (string, error) {
	dir := component.DownloadPath
	if err := os.MkdirAll(dir, 0o755); err != nil {
		slog.Error("failed to create output directory", "dir", dir, "error", err)
		return "", fmt.Errorf("create directory %s: %w", dir, err)
	}

	finalPath := filepath.Join(dir, asset.Name)
	partPath := finalPath + partSuffix

	slog.Info("downloading asset",
		"component", component.ID,
		"asset", asset.Name,
		"size", asset.Size,
		"to", finalPath,
	)
	if err := s.downloadToFile(ctx, asset, partPath, component.ID, reporter); err != nil {
		slog.Error("asset download failed", "component", component.ID, "asset", asset.Name, "error", err)
		_ = os.Remove(partPath)
		return "", err
	}

	if err := os.Rename(partPath, finalPath); err != nil {
		slog.Error("failed to finalize download", "component", component.ID, "asset", asset.Name, "error", err)
		_ = os.Remove(partPath)
		return "", fmt.Errorf("finalize download %s: %w", asset.Name, err)
	}

	slog.Info("asset downloaded", "component", component.ID, "saved_to", finalPath)
	return finalPath, nil
}

func (s *Storage) downloadToFile(
	ctx context.Context,
	asset entity.Asset,
	destPath string,
	componentID string,
	reporter port.ProgressReporter,
) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.BrowserDownloadURL, nil)
	if err != nil {
		return fmt.Errorf("create download request: %w", err)
	}
	req.Header.Set("User-Agent", "rehlds-downloader")

	slog.Debug("starting http download", "component", componentID, "url", asset.BrowserDownloadURL)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", asset.Name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %s", asset.Name, resp.Status)
	}

	total := asset.Size
	if resp.ContentLength > 0 {
		total = resp.ContentLength
	}

	file, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("create file %s: %w", destPath, err)
	}
	defer file.Close()

	var downloaded int64
	buf := make([]byte, 32*1024)
	lastReport := time.Time{}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := file.Write(buf[:n]); writeErr != nil {
				return fmt.Errorf("write file %s: %w", destPath, writeErr)
			}
			downloaded += int64(n)

			if reporter != nil && (downloaded == total || time.Since(lastReport) > 100*time.Millisecond) {
				reporter(componentID, downloaded, total)
				lastReport = time.Now()
			}
		}

		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return fmt.Errorf("read response body: %w", readErr)
		}
	}

	if reporter != nil {
		reporter(componentID, downloaded, total)
	}

	return nil
}

// CleanupPartFiles removes incomplete .part downloads under outputDir.
func CleanupPartFiles(outputDir string) error {
	return filepath.WalkDir(outputDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			slog.Warn("error walking output dir during cleanup", "path", path, "error", err)
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), partSuffix) {
			slog.Info("removing incomplete download", "path", path)
			return os.Remove(path)
		}
		return nil
	})
}

var _ port.FileStorage = (*Storage)(nil)
