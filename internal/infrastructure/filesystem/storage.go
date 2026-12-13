package filesystem

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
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
	// rateLimitBytesPerSec throttles downloads; 0 means unlimited.
	rateLimitBytesPerSec int64
}

// NewStorage creates a filesystem-backed file storage adapter. A positive
// rateLimitBytesPerSec simulates slow connections for testing purposes.
func NewStorage(rateLimitBytesPerSec int64) *Storage {
	return &Storage{
		httpClient:           &http.Client{Timeout: 0}, // no timeout; ctx controls cancellation
		rateLimitBytesPerSec: rateLimitBytesPerSec,
	}
}

// DownloadAsset saves an asset into dir (the runtime-owned staging directory),
// using atomic rename from .part file.
func (s *Storage) DownloadAsset(
	ctx context.Context,
	dir string,
	componentID string,
	asset entity.Asset,
	sourceID string,
	reporter port.ProgressReporter,
) (result string, resultErr error) {
	ctx, endSpan := port.BeginSpan(ctx, "op_asset_stage", true)
	defer func() { endSpan(resultErr) }()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		slog.Error("failed to create output directory", "dir", dir, "error", err)
		port.Observe(ctx, "transfer_disk_error", 0, 1, 1)
		return "", fmt.Errorf("create directory %s: %w", dir, err)
	}

	finalPath := filepath.Join(dir, asset.Name)
	partPath := finalPath + partSuffix

	skipped, err := s.skipDownloadIfAlreadyPresent(finalPath, asset)
	if err != nil {
		slog.Error("failed to inspect existing asset", "component", componentID, "asset", asset.Name, "error", err)
		return "", err
	}
	if skipped {
		if reporter != nil {
			reporter(sourceID, asset.Size, asset.Size, "Skipped (cached)")
		}
		slog.Info("asset already exists, skipping download", "component", componentID, "asset", asset.Name, "path", finalPath)
		return finalPath, nil
	}

	slog.Info("downloading asset",
		"component", componentID,
		"asset", asset.Name,
		"size", asset.Size,
		"to", finalPath,
	)
	if err := s.downloadToFile(ctx, asset, partPath, sourceID, reporter); err != nil {
		slog.Error("asset download failed", "component", componentID, "asset", asset.Name, "error", err)
		_ = os.Remove(partPath)
		return "", err
	}

	_, endPromote := port.BeginSpan(ctx, "op_asset_promote", false)
	promoteErr := os.Rename(partPath, finalPath)
	endPromote(promoteErr)
	if err := promoteErr; err != nil {
		slog.Error("failed to finalize download", "component", componentID, "asset", asset.Name, "error", err)
		_ = os.Remove(partPath)
		port.Observe(ctx, "transfer_disk_error", 0, 1, 1)
		return "", fmt.Errorf("finalize download %s: %w", asset.Name, err)
	}

	slog.Info("asset downloaded", "component", componentID, "saved_to", finalPath)
	return finalPath, nil
}

func (s *Storage) downloadToFile(
	ctx context.Context,
	asset entity.Asset,
	destPath string,
	sourceID string,
	reporter port.ProgressReporter,
) (resultErr error) {
	ctx, endSpan := port.BeginSpan(ctx, "op_transfer", false)
	defer func() { endSpan(resultErr) }()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.BrowserDownloadURL, nil)
	if err != nil {
		port.Observe(ctx, "transfer_url_error", 0, 1, 1)
		return fmt.Errorf("create download request: %w", err)
	}
	req.Header.Set("User-Agent", "rehlds-downloader")

	slog.Debug("starting http download", "source", sourceID, "url", asset.BrowserDownloadURL)
	startRequest := time.Now()
	_, endHeaders := port.BeginSpan(ctx, "op_http_headers", false)
	resp, err := s.httpClient.Do(req)
	if err == nil && resp.StatusCode != http.StatusOK {
		endHeaders(fmt.Errorf("non-success response"))
	} else {
		endHeaders(err)
	}
	if err != nil {
		var networkErr net.Error
		switch {
		case errors.Is(err, context.Canceled):
		case errors.Is(err, context.DeadlineExceeded), errors.As(err, &networkErr) && networkErr.Timeout():
			port.Observe(ctx, "transfer_timeout_error", time.Since(startRequest), 1, 1)
		default:
			port.Observe(ctx, "transfer_network_error", time.Since(startRequest), 1, 1)
		}
		return fmt.Errorf("download %s: %w", asset.Name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		phase := "transfer_http_other_error"
		switch resp.StatusCode / 100 {
		case 4:
			phase = "transfer_http_4xx_error"
		case 5:
			phase = "transfer_http_5xx_error"
		}
		port.Observe(ctx, phase, time.Since(startRequest), 1, 1)
		return fmt.Errorf("download %s: HTTP %s", asset.Name, resp.Status)
	}

	_, endBody := port.BeginSpan(ctx, "op_transfer_body", false)
	defer func() { endBody(resultErr) }()
	total := asset.Size
	if resp.ContentLength > 0 {
		total = resp.ContentLength
	}

	file, err := os.Create(destPath)
	if err != nil {
		port.Observe(ctx, "transfer_disk_error", 0, 1, 1)
		return fmt.Errorf("create file %s: %w", destPath, err)
	}
	defer file.Close()

	var downloaded int64
	buf := make([]byte, 32*1024)
	lastReport := time.Time{}
	var start time.Time
	if s.rateLimitBytesPerSec > 0 {
		start = time.Now()
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := file.Write(buf[:n]); writeErr != nil {
				port.Observe(ctx, "transfer_disk_error", 0, 1, 1)
				return fmt.Errorf("write file %s: %w", destPath, writeErr)
			}
			downloaded += int64(n)

			if s.rateLimitBytesPerSec > 0 {
				if err := s.waitForRate(ctx, downloaded, start); err != nil {
					return err
				}
			}

			if reporter != nil && (downloaded == total || time.Since(lastReport) > 100*time.Millisecond) {
				reporter(sourceID, downloaded, total, "")
				lastReport = time.Now()
			}
		}

		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			if ctx.Err() == nil {
				port.Observe(ctx, "transfer_read_error", time.Since(startRequest), 1, 1)
			}
			return fmt.Errorf("read response body: %w", readErr)
		}
	}

	if reporter != nil {
		reporter(sourceID, downloaded, total, "")
	}

	return nil
}

// waitForRate paces the download so the running average never exceeds the
// configured bytes-per-second limit; it simulates a slow connection.
func (s *Storage) waitForRate(ctx context.Context, downloaded int64, start time.Time) error {
	elapsed := time.Since(start)
	expected := time.Duration(downloaded) * time.Second / time.Duration(s.rateLimitBytesPerSec)
	if wait := expected - elapsed; wait > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	return nil
}

func (s *Storage) skipDownloadIfAlreadyPresent(finalPath string, asset entity.Asset) (bool, error) {
	info, err := os.Stat(finalPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("stat existing asset %s: %w", finalPath, err)
	}
	if asset.Size <= 0 {
		// Unknown expected size (e.g. direct HTTP sources): any non-empty
		// local copy counts as cached since there is nothing to compare.
		return info.Size() > 0, nil
	}
	if info.Size() == asset.Size {
		return true, nil
	}
	if err := os.Remove(finalPath); err != nil {
		return false, fmt.Errorf("remove stale asset %s: %w", finalPath, err)
	}
	return false, nil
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
