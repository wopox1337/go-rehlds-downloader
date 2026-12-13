package telemetry

import (
	"fmt"
	"net"
	"net/http"
	"sort"
	"sync"
)

// Metrics keeps bounded, in-memory aggregate counters. No versions, addresses,
// session IDs or free-form values become Prometheus labels.
type Metrics struct {
	mu     sync.Mutex
	counts map[string]uint64
}

func metric(name string, labels ...string) string {
	s := name
	for i := 0; i < len(labels); i += 2 {
		if i == 0 {
			s += "{"
		} else {
			s += ","
		}
		s += fmt.Sprintf("%s=%q", labels[i], labels[i+1])
	}
	if len(labels) > 0 {
		s += "}"
	}
	return s
}
func (m *Metrics) add(key string, n int) {
	if m.counts == nil {
		m.counts = make(map[string]uint64)
	}
	m.counts[key] += uint64(n)
}
func (m *Metrics) accept(r Run) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.add(metric("downloader_runs_total", "operation", r.Action, "outcome", r.Result), 1)
	for _, p := range r.Phases {
		m.add(metric("downloader_phase_reports_total", "stage", p.Name), 1)
		m.add(metric("downloader_stage_attempts_total", "stage", p.Name), p.Total)
		m.add(metric("downloader_stage_failures_total", "stage", p.Name), p.Failed)
	}
	for _, p := range r.Operations {
		m.add(metric("downloader_stage_attempts_total", "stage", p.Name), p.Total)
		m.add(metric("downloader_stage_failures_total", "stage", p.Name), p.Failed)
		m.add(metric("downloader_operation_run_max_duration_total", "stage", p.Name, "bucket", p.Timing), 1)
	}
	for _, c := range r.Choices {
		m.add(metric("downloader_choices_total", "component", c.Component, "state", c.State), 1)
	}
}
func (m *Metrics) request(result string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.add(metric("downloader_relay_requests_total", "result", result), 1)
}

func (m *Metrics) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path != "/metrics" {
		http.NotFound(w, req)
		return
	}
	if req.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	m.mu.Lock()
	lines := make([]string, 0, len(m.counts))
	for k, v := range m.counts {
		lines = append(lines, fmt.Sprintf("%s %d\n", k, v))
	}
	m.mu.Unlock()
	sort.Strings(lines)
	for _, line := range lines {
		_, _ = fmt.Fprint(w, line)
	}
}

// ValidMetricsAddress refuses wildcard, DNS and public addresses. Use a
// same-host Prometheus/Grafana Alloy scrape or a separately secured proxy.
func ValidMetricsAddress(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
