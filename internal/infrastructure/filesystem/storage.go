package filesystem

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	if !filepath.IsLocal(asset.Name) || asset.Name == "." || strings.ContainsAny(asset.Name, `/\:`) {
		return "", fmt.Errorf("invalid archive filename %q", asset.Name)
	}
	expected, err := parseDigest(asset.Digest)
	if err != nil {
		return "", fmt.Errorf("asset %s: %w", asset.Name, err)
	}
	if expected == "" {
		slog.Warn("SHA-256 verification unavailable", "component", componentID, "asset", asset.Name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		slog.Error("failed to create output directory", "dir", dir, "error", err)
		port.Observe(ctx, "transfer_disk_error", 0, 1, 1)
		return "", fmt.Errorf("create directory %s: %w", dir, err)
	}

	finalPath := filepath.Join(dir, asset.Name)

	skipped, err := s.skipDownloadIfAlreadyPresent(ctx, finalPath, asset, expected)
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
	part, err := os.CreateTemp(dir, ".download-*"+partSuffix)
	if err != nil {
		return "", fmt.Errorf("create download staging file: %w", err)
	}
	partPath := part.Name()
	defer os.Remove(partPath)
	if err := s.downloadToFile(ctx, asset, part, expected, sourceID, reporter); err != nil {
		_ = part.Close()
		slog.Error("asset download failed", "component", componentID, "asset", asset.Name, "error", err)
		_ = os.Remove(partPath)
		return "", err
	}

	if err := part.Close(); err != nil {
		return "", fmt.Errorf("close staged download: %w", err)
	}
	if err := ctx.Err(); err != nil {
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
	file *os.File,
	expected string,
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
		if ctx.Err() == nil && (errors.Is(err, context.DeadlineExceeded) || errors.As(err, &networkErr) && networkErr.Timeout()) {
			return fmt.Errorf("%w: %s; retry later", entity.ErrAssetTransient, asset.Name)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("could not connect to release asset %s; retry or check network access", asset.Name)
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
		switch {
		case resp.StatusCode == http.StatusNotFound:
			return fmt.Errorf("release asset %s is missing (HTTP 404); use --refresh to check whether the release changed", asset.Name)
		case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode >= 500:
			return fmt.Errorf("%w: %s (HTTP %d); retry later", entity.ErrAssetTransient, asset.Name, resp.StatusCode)
		default:
			return fmt.Errorf("download release asset %s: HTTP %s", asset.Name, resp.Status)
		}
	}

	_, endBody := port.BeginSpan(ctx, "op_transfer_body", false)
	defer func() { endBody(resultErr) }()
	total := asset.Size
	if resp.ContentLength > 0 {
		total = resp.ContentLength
	}

	digest := sha256.New()
	var target io.Writer = file
	if expected != "" {
		target = io.MultiWriter(file, digest)
	}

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
			if _, writeErr := target.Write(buf[:n]); writeErr != nil {
				port.Observe(ctx, "transfer_disk_error", 0, 1, 1)
				return fmt.Errorf("write file %s: %w", file.Name(), writeErr)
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
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(readErr, io.ErrUnexpectedEOF) {
				return fmt.Errorf("%w: %s (connection ended early); retry later", entity.ErrAssetTransient, asset.Name)
			}
			return fmt.Errorf("could not read release asset %s; retry or check network access", asset.Name)
		}
	}

	if downloaded == 0 || asset.Size > 0 && downloaded != asset.Size {
		return fmt.Errorf("asset %s: unexpected download size %d (expected %d)", asset.Name, downloaded, asset.Size)
	}
	if expected != "" && hex.EncodeToString(digest.Sum(nil)) != expected {
		return fmt.Errorf("asset %s: SHA-256 mismatch", asset.Name)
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

func parseDigest(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	encoded, ok := strings.CutPrefix(value, "sha256:")
	decoded, err := hex.DecodeString(encoded)
	if !ok || err != nil || len(decoded) != sha256.Size {
		return "", fmt.Errorf("invalid or unsupported expected SHA-256 digest")
	}
	return strings.ToLower(encoded), nil
}

func (s *Storage) skipDownloadIfAlreadyPresent(ctx context.Context, finalPath string, asset entity.Asset, expected string) (bool, error) {
	info, err := os.Lstat(finalPath)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("stat existing asset %s: %w", finalPath, err)
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("existing asset %s is not a regular file", finalPath)
	}
	if info.Size() == 0 || asset.Size > 0 && info.Size() != asset.Size {
		return false, nil
	}
	if expected == "" {
		return true, nil
	}
	file, err := os.Open(finalPath)
	if err != nil {
		return false, fmt.Errorf("read cached asset: %w", err)
	}
	defer file.Close()
	digest := sha256.New()
	buf := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		n, err := file.Read(buf)
		_, _ = digest.Write(buf[:n])
		if err == io.EOF {
			return hex.EncodeToString(digest.Sum(nil)) == expected, nil
		}
		if err != nil {
			return false, fmt.Errorf("hash cached asset: %w", err)
		}
	}
}

var _ port.FileStorage = (*Storage)(nil)
