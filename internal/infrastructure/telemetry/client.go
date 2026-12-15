// Package telemetry records explicitly requested local diagnostic traces.
package telemetry

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

type Reporter struct {
	start     time.Time
	mu        sync.Mutex
	tracePath string
	trace     []traceEvent
}

func New(getenv func(string) string) *Reporter {
	if path := strings.TrimSpace(getenv("REHLDS_TRACE_FILE")); path != "" {
		return &Reporter{start: time.Now(), tracePath: path}
	}
	return nil
}

func (r *Reporter) Context(ctx context.Context) context.Context {
	if r == nil {
		return ctx
	}
	return port.WithSpans(port.WithDiagnostics(ctx, r.observe), r.recordSpan)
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
}

func (r *Reporter) Finish(action string, code int, cancelled bool) {
	if r == nil || !validAction(action) {
		return
	}
	r.mu.Lock()
	trace := append([]traceEvent(nil), r.trace...)
	r.mu.Unlock()
	args := map[string]int{"exit_code": code}
	if cancelled {
		args["cancelled"] = 1
	}
	trace = append(trace, traceEvent{Name: action, Category: "run", Kind: "X", Duration: max(1, time.Since(r.start).Microseconds()), PID: 1, Args: args})
	if err := writeTrace(r.tracePath, trace); err != nil {
		fmt.Fprintf(os.Stderr, "could not save local trace: %v\n", err)
	}
}

func clamp(n int) int { return min(max(n, 0), 100) }

func validAction(s string) bool {
	switch s {
	case "tui", "download", "stock", "list", "resolve", "plan", "install", "manifest_validate", "export_catalog":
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

func oneOf(s string, allowed ...string) bool {
	for _, a := range allowed {
		if s == a {
			return true
		}
	}
	return false
}
