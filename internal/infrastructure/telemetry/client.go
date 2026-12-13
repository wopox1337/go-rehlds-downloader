// Package telemetry implements explicit opt-in usage metrics for the binary.
package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

const maxPhases = 20

var releaseVersion = regexp.MustCompile(`^v?[0-9]{1,5}\.[0-9]{1,5}\.[0-9]{1,5}(?:-(?:alpha|beta|rc)(?:\.[0-9]{1,5})?)?$`)

type Phase struct {
	Name   string `json:"name"`
	Timing string `json:"timing"`
	Total  int    `json:"total"`
	Failed int    `json:"failed"`
}

type Run struct {
	Schema  int     `json:"schema"`
	Action  string  `json:"action"`
	Result  string  `json:"result"`
	Version string  `json:"version"`
	OS      string  `json:"os"`
	Arch    string  `json:"arch"`
	Timing  string  `json:"timing"`
	Phases  []Phase `json:"phases,omitempty"`
}

type Reporter struct {
	url    string
	client *http.Client
	start  time.Time
	run    Run
	mu     sync.Mutex
}

// New returns nil unless explicitly enabled and given a plain HTTPS collector
// URL. DO_NOT_TRACK=1 overrides opt-in. The binary never has vendor credentials.
func New(getenv func(string) string, version string) *Reporter {
	if getenv("REHLDS_TELEMETRY") != "1" || getenv("DO_NOT_TRACK") == "1" {
		return nil
	}
	u, err := url.Parse(getenv("REHLDS_TELEMETRY_URL"))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil
	}
	if !releaseVersion.MatchString(version) {
		version = "dev"
	}
	return &Reporter{url: u.String(), client: noRedirectClient(750 * time.Millisecond), start: time.Now(),
		run: Run{Schema: 1, Version: version, OS: runtime.GOOS, Arch: runtime.GOARCH}}
}

func noRedirectClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (r *Reporter) Context(ctx context.Context) context.Context {
	if r == nil {
		return ctx
	}
	return port.WithDiagnostics(ctx, r.observe)
}

func (r *Reporter) observe(name string, elapsed time.Duration, total, failed int) {
	if !validPhase(name) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if strings.HasPrefix(name, "tui_") && name != "tui_done" {
		for _, p := range r.run.Phases {
			if p.Name == name {
				return
			}
		}
	}
	if len(r.run.Phases) < maxPhases {
		r.run.Phases = append(r.run.Phases, Phase{name, timing(elapsed), clamp(total), clamp(failed)})
	}
}

// Finish submits one bounded batch, without retrying, logging, storing or
// modifying the command result. A cancelled user operation can still report
// its aggregate outcome if consent is present.
func (r *Reporter) Finish(action string, code int, cancelled bool) {
	if r == nil || !validAction(action) {
		return
	}
	r.mu.Lock()
	r.run.Action, r.run.Timing = action, timing(time.Since(r.start))
	switch {
	case cancelled:
		r.run.Result = "cancelled"
	case code == 0:
		r.run.Result = "ok"
	case code == 2:
		r.run.Result = "usage_error"
	case code == 3:
		r.run.Result = "resolution_error"
	default:
		r.run.Result = "failed"
	}
	data, err := json.Marshal(r.run)
	r.mu.Unlock()
	if err != nil {
		return
	}
	req, err := http.NewRequest(http.MethodPost, r.url, bytes.NewReader(data))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
}

func timing(d time.Duration) string {
	switch {
	case d < 100*time.Millisecond:
		return "lt_100ms"
	case d < time.Second:
		return "lt_1s"
	case d < 10*time.Second:
		return "lt_10s"
	case d < time.Minute:
		return "lt_1m"
	default:
		return "gte_1m"
	}
}
func clamp(n int) int { return min(max(n, 0), 100) }

func validAction(s string) bool {
	switch s {
	case "tui", "download", "list", "resolve", "plan", "install", "manifest_validate", "export_catalog":
		return true
	}
	return false
}
func validPhase(s string) bool {
	switch s {
	case "resolve_artifacts", "download_artifacts", "install_artifacts", "tui_os", "tui_select", "tui_version", "tui_confirm", "tui_download", "tui_done":
		return true
	}
	return false
}

func (r Run) valid() bool {
	if r.Schema != 1 || !validAction(r.Action) || !isTiming(r.Timing) || len(r.Phases) > maxPhases {
		return false
	}
	if r.Version != "dev" && !releaseVersion.MatchString(r.Version) {
		return false
	}
	if !oneOf(r.OS, "linux", "windows", "darwin", "freebsd", "openbsd", "netbsd", "android", "ios", "dragonfly", "aix", "illumos", "solaris", "plan9", "js", "wasip1") ||
		!oneOf(r.Arch, "amd64", "386", "arm", "arm64", "loong64", "mips", "mipsle", "mips64", "mips64le", "ppc64", "ppc64le", "riscv64", "s390x", "wasm") ||
		!oneOf(r.Result, "ok", "failed", "cancelled", "usage_error", "resolution_error") {
		return false
	}
	for _, p := range r.Phases {
		if !validPhase(p.Name) || !isTiming(p.Timing) || p.Total != clamp(p.Total) ||
			p.Failed != clamp(p.Failed) || p.Failed > p.Total {
			return false
		}
	}
	return true
}
func isTiming(s string) bool { return oneOf(s, "lt_100ms", "lt_1s", "lt_10s", "lt_1m", "gte_1m") }
func oneOf(s string, allowed ...string) bool {
	for _, a := range allowed {
		if s == a {
			return true
		}
	}
	return false
}
