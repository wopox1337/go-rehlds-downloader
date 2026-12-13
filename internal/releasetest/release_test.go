package releasetest

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestPackagedDownloader drives the actual executable through a deterministic
// fixture, with no external service or real game server.
func TestPackagedDownloader(t *testing.T) {
	binary := os.Getenv("REHLDS_TEST_BINARY")
	if binary == "" {
		t.Skip("set REHLDS_TEST_BINARY to exercise the packaged executable")
	}
	binary, err := filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}
	version := os.Getenv("REHLDS_TEST_VERSION")
	if version == "" {
		t.Fatal("REHLDS_TEST_VERSION is required with REHLDS_TEST_BINARY")
	}
	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	w, err := zw.Create("bundle/plugin.amxx")
	if err != nil {
		t.Fatal(err)
	}
	const fixture = "fixture payload"
	if _, err := w.Write([]byte(fixture)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fixture.zip" {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(archive.Len()))
		if r.Method == http.MethodGet {
			_, _ = w.Write(archive.Bytes())
		}
	}))
	defer server.Close()

	catalog := filepath.Join(filepath.Dir(binary), "components.yaml")
	if _, err := os.Lstat(catalog); !os.IsNotExist(err) {
		t.Fatalf("will not modify an existing catalog: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(catalog) })
	writeCatalog := func(url, digest string) {
		t.Helper()
		value := fmt.Sprintf(`version: "1.0"
components:
  - id: fixture
    name: Fixture
    games: [cstrike]
    supported_os: [linux, win32]
    sources:
      - kind: http
        url: %q
        sha256: %q
    install_plan:
      - op: extract
        from: bundle/*
        to: cstrike/addons/amxmodx/plugins/
      - op: patch
        file: cstrike/addons/amxmodx/configs/plugins.ini
        action: append_unique
        value: plugin.amxx
`, url, digest)
		if err := os.WriteFile(catalog, []byte(value), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(dir string, args ...string) (string, error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "DO_NOT_TRACK=1", "REHLDS_TELEMETRY=0")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run(t.TempDir(), "--version")
	matchedVersion := false
	for line := range strings.SplitSeq(out, "\n") {
		if fields := strings.Fields(line); len(fields) == 3 && fields[0] == "go-rehlds-downloader" && fields[1] == "version" && fields[2] == version {
			matchedVersion = true
		}
	}
	if err != nil || !matchedVersion {
		t.Fatalf("packaged --version = %q, %v; want %q", out, err, version)
	}

	dir := t.TempDir()
	args := []string{"install", "--component", "fixture", "--game", "cstrike", "--os", "linux", "--output", dir, "--refresh"}
	want := map[string]string{
		"dist/cstrike/addons/amxmodx/plugins/plugin.amxx": fixture,
		"dist/cstrike/addons/amxmodx/configs/plugins.ini": "plugin.amxx\n",
	}
	checkOutput := func() {
		t.Helper()
		for rel, value := range want {
			data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
			if err != nil || string(data) != value {
				t.Fatalf("%s = %q, %v; want %q", rel, data, err, value)
			}
		}
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(archive.Bytes()))
	writeCatalog(server.URL+"/fixture.zip", sum)
	for range 2 {
		if out, err := run(dir, args...); err != nil {
			t.Fatalf("successful install: %v\n%s", err, out)
		}
		checkOutput()
	}
	writeCatalog(server.URL+"/fixture.zip", strings.Repeat("0", sha256.Size*2))
	if out, err := run(dir, args...); err == nil || !strings.Contains(out, "SHA-256 mismatch") {
		t.Fatalf("digest failure = %q, %v", out, err)
	}
	checkOutput()
	writeCatalog(server.URL+"/unavailable.zip", sum)
	if out, err := run(dir, args...); err == nil || !strings.Contains(out, "503") {
		t.Fatalf("download failure = %q, %v", out, err)
	}
	checkOutput()
}
