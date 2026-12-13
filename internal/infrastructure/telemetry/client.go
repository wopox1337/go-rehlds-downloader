// Package telemetry implements explicit opt-in usage metrics for the binary.
package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

const maxPhases = 30

var releaseVersion = regexp.MustCompile(`^v?[0-9]{1,5}\.[0-9]{1,5}\.[0-9]{1,5}(?:-(?:alpha|beta|rc)(?:\.[0-9]{1,5})?)?$`)

type Phase struct {
	Name   string `json:"name"`
	Timing string `json:"timing"`
	Total  int    `json:"total"`
	Failed int    `json:"failed"`
}

type Run struct {
	Schema     int      `json:"schema"`
	Action     string   `json:"action"`
	Result     string   `json:"result"`
	Version    string   `json:"version"`
	OS         string   `json:"os"`
	Arch       string   `json:"arch"`
	Timing     string   `json:"timing"`
	Phases     []Phase  `json:"phases,omitempty"`
	Choices    []Choice `json:"choices,omitempty"`
	Operations []Phase  `json:"operations,omitempty"`
}

type Reporter struct {
	url            string
	client         *http.Client
	start          time.Time
	run            Run
	mu             sync.Mutex
	enabled        bool
	pendingDefault bool
	releaseDefault bool
	tracePath      string
	trace          []traceEvent
}

// New honors the packaged release default and explicit environment overrides.
// A local trace is independent. The downloader never has vendor credentials.
func New(getenv func(string) string, version string) *Reporter {
	return newReporter(getenv, version, false)
}

// NewInteractive defers the release default until the user continues past
// the welcome notice. A local trace or explicit opt-in behaves independently.
func NewInteractive(getenv func(string) string, version string) *Reporter {
	return newReporter(getenv, version, true)
}

// DefaultCollector may be set by release packaging after a collector is live.
// It is a public URL, never a secret.
var DefaultCollector string

// ReleaseDefault is set to "1" by early-release packaging. It never trusts a
// runtime endpoint override and does nothing without a packaged collector.
var ReleaseDefault string

func newReporter(getenv func(string) string, version string, interactive bool) *Reporter {
	setting := getenv("REHLDS_TELEMETRY")
	enabled := setting == "1"
	tracePath := getenv("REHLDS_TRACE_FILE")
	raw := getenv("REHLDS_TELEMETRY_URL")
	if raw == "" {
		raw = DefaultCollector
	}
	releaseDefault := setting == "" && ReleaseDefault == "1" && DefaultCollector != "" && raw == DefaultCollector
	if setting == "0" || getenv("DO_NOT_TRACK") == "1" || (!enabled && !releaseDefault && !interactive) {
		raw = ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		u = nil
	}
	if u == nil && tracePath == "" {
		return nil
	}
	endpoint := ""
	if u != nil {
		endpoint = u.String()
	}
	if !releaseVersion.MatchString(version) {
		version = "dev"
	}
	return &Reporter{url: endpoint, enabled: endpoint != "" && (enabled || releaseDefault && !interactive),
		pendingDefault: endpoint != "" && releaseDefault && interactive,
		releaseDefault: endpoint != "" && releaseDefault && !interactive, tracePath: tracePath, client: noRedirectClient(750 * time.Millisecond), start: time.Now(),
		run: Run{Schema: 1, Version: version, OS: runtime.GOOS, Arch: runtime.GOARCH}}
}

func noRedirectClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (r *Reporter) Context(ctx context.Context) context.Context {
	if r == nil {
		return ctx
	}
	return port.WithSpans(port.WithChoices(port.WithDiagnostics(ctx, r.observe), r.observeChoices), r.recordSpan)
}

func (r *Reporter) observe(name string, elapsed time.Duration, total, failed int) {
	if !validPhase(name) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tracePath != "" && len(r.trace) < 2048 {
		end := time.Since(r.start)
		if traceLane(name) == 2 {
			elapsed = 0
		}
		r.trace = append(r.trace, traceEvent{Name: name, Category: "downloader", Kind: "X",
			Start: max(0, (end - elapsed).Microseconds()), Duration: max(1, elapsed.Microseconds()), PID: 1, TID: traceLane(name),
			Args: map[string]int{"total": clamp(total), "failed": clamp(failed)}})
	}
	if !r.enabled {
		return
	}
	if strings.HasSuffix(name, "_error") || name == "tui_preview" {
		for i := range r.run.Phases {
			if r.run.Phases[i].Name == name {
				p := &r.run.Phases[i]
				p.Total = clamp(p.Total + total)
				p.Failed = clamp(p.Failed + failed)
				return
			}
		}
	}
	if strings.HasPrefix(name, "tui_") && name != "tui_done" && name != "tui_preview" {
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
	var data []byte
	var err error
	if r.enabled {
		data, err = json.Marshal(r.run)
	}
	trace, tracePath := append([]traceEvent(nil), r.trace...), r.tracePath
	r.mu.Unlock()
	if tracePath != "" {
		trace = append(trace, traceEvent{Name: action, Category: "run", Kind: "X", Duration: max(1, time.Since(r.start).Microseconds()), PID: 1, TID: 0, Args: map[string]int{"exit_code": code}})
		if traceErr := writeTrace(tracePath, trace); traceErr != nil {
			fmt.Fprintf(os.Stderr, "could not save local trace: %v\n", traceErr)
		}
	}
	if data == nil {
		return
	}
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
	case "resolve_artifacts", "download_artifacts", "install_artifacts", "tui_welcome", "tui_os", "tui_select", "tui_version", "tui_confirm", "tui_download", "tui_done", "tui_preview", "tui_narrow_terminal",
		"dependency_error", "release_lookup_error", "asset_pattern_error", "asset_missing_error",
		"transfer_http_4xx_error", "transfer_http_5xx_error", "transfer_http_other_error",
		"transfer_network_error", "transfer_timeout_error", "transfer_read_error", "transfer_disk_error",
		"transfer_url_error", "extract_error", "patch_error", "install_fs_error", "install_plan_error",
		"cleanup_error", "startup_error":
		return true
	}
	return false
}

func (r Run) valid() bool {
	if !validOperations(r.Operations) || !validChoices(r.Choices) || r.Schema != 1 || !validAction(r.Action) || !isTiming(r.Timing) || len(r.Phases) > maxPhases {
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
