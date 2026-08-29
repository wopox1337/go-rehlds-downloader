package logging

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/cache"
)

func TestParseLevel(t *testing.T) {
	cases := []struct {
		in   string
		want slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"DEBUG", slog.LevelDebug},
		{"info", slog.LevelInfo},
		{"", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"warning", slog.LevelWarn},
		{"error", slog.LevelError},
	}
	for _, c := range cases {
		got, err := ParseLevel(c.in)
		if err != nil {
			t.Errorf("ParseLevel(%q) error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseLevel(%q) = %v, want %v", c.in, got, c.want)
		}
	}

	if _, err := ParseLevel("verbose"); err == nil {
		t.Error("ParseLevel(verbose) should error")
	}
}

func TestSetupTruncatesPreviousRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "downloader.log")

	if err := os.WriteFile(path, []byte("stale content\n"), 0o644); err != nil {
		t.Fatalf("write stale file: %v", err)
	}

	logger, err := Setup("debug", path)
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	logger.Info("fresh run")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if strings.Contains(string(data), "stale content") {
		t.Error("log file was not truncated on startup")
	}
	if !strings.Contains(string(data), "fresh run") {
		t.Errorf("log file missing new entry: %q", data)
	}
}

func TestDefaultPathNamedAfterBinary(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Skipf("os.Executable() failed: %v", err)
	}
	wantName := strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe)) + ".log"

	path := DefaultPath()
	if filepath.Base(path) != wantName {
		t.Errorf("DefaultPath() = %q, base = %q; want log named after binary %q", path, filepath.Base(path), wantName)
	}
}

func TestDefaultPathBesideCache(t *testing.T) {
	cachePath, ok := cache.PathFor(".releases-cache.json")
	if !ok {
		t.Fatal("cache.PathFor() returned no writable location")
	}

	if dir := filepath.Dir(DefaultPath()); dir != filepath.Dir(cachePath) {
		t.Errorf("log dir %q differs from cache dir %q", dir, filepath.Dir(cachePath))
	}
}
