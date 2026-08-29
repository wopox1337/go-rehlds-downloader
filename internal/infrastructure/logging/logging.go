package logging

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/cache"
)

// defaultFileName is the fallback log file (in the working directory) used
// when no writable location next to the binary is available.
const defaultFileName = "downloader.log"

// DefaultPath returns the log file for the current run. It is named after the
// executable (e.g. go-rehlds-downloader.log) and placed next to the binary,
// falling back to the OS user cache dir — the same location resolution the
// release/catalog caches use. Falls back to an in-directory downloader.log
// when no writable location exists.
func DefaultPath() string {
	exe, err := os.Executable()
	if err == nil {
		base := strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
		if p, ok := cache.PathFor(base + ".log"); ok {
			return p
		}
	}
	return defaultFileName
}

// Setup opens the log file (overwriting any previous run), creates a slog
// logger at the given level and registers it as the process default.
func Setup(levelStr string, path string) (*slog.Logger, error) {
	level, err := ParseLevel(levelStr)
	if err != nil {
		return nil, err
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open log file %s: %w", path, err)
	}

	logger := slog.New(slog.NewTextHandler(file, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)
	return logger, nil
}

// ParseLevel maps a case-insensitive level string to slog.Level.
func ParseLevel(s string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug, nil
	case "", "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("invalid log level %q (want debug, info, warn, error)", s)
	}
}
