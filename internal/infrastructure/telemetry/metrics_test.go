package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

func TestPrivateMetricsAndOperationBreakdown(t *testing.T) {
	r := newReporter(func(k string) string {
		return map[string]string{"REHLDS_TELEMETRY": "1", "REHLDS_TELEMETRY_URL": "https://test.invalid", "REHLDS_TRACE_FILE": "unused"}[k]
	}, "1.0.0-beta.1", false)
	ctx := r.Context(context.Background())
	parent, endParent := port.BeginSpan(ctx, "op_asset_stage", true)
	child, endChild := port.BeginSpan(parent, "op_transfer", false)
	_, endHeaders := port.BeginSpan(child, "op_http_headers", false)
	endHeaders(context.DeadlineExceeded)
	endChild(context.DeadlineExceeded)
	endParent(context.DeadlineExceeded)
	_, cancelled := port.BeginSpan(ctx, "op_asset_stage", true)
	cancelled(context.Canceled)
	_, hidden := port.BeginSpan(ctx, "/private/server/token", true)
	hidden(nil)
	if len(r.trace) != 4 || len(r.run.Operations) != 3 || r.trace[0].TID != r.trace[2].TID || r.trace[0].TID == r.trace[3].TID {
		t.Fatal(r.trace, r.run.Operations)
	}
	r.run.Action, r.run.Result, r.run.Timing = "install", "failed", "lt_1s"
	m := &Metrics{}
	h := &relay{providers: []provider{func(context.Context, string, Run) bool { return false }}, slots: make(chan struct{}, 1), metrics: m}
	payload, _ := json.Marshal(r.run)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/events", bytes.NewReader(payload)))
	if w.Code != 502 {
		t.Fatalf("expected vendor failure: %d", w.Code)
	}
	w = httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, want := range []string{
		`downloader_runs_total{operation="install",outcome="failed"} 1`,
		`downloader_stage_attempts_total{stage="op_http_headers"} 1`,
		`downloader_stage_failures_total{stage="op_transfer"} 1`,
		`downloader_relay_requests_total{result="vendor_failure"} 1`,
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Fatalf("missing %s: %s", want, w.Body.String())
		}
	}
	if strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "beta") {
		t.Fatal(w.Body.String())
	}
	for _, addr := range []string{":9091", "0.0.0.0:9091", "[::]:9091", "example.com:9091"} {
		if ValidMetricsAddress(addr) {
			t.Fatal(addr)
		}
	}
	if !ValidMetricsAddress("127.0.0.1:9091") || !ValidMetricsAddress("[::1]:9091") {
		t.Fatal("loopback rejected")
	}
	r.recordSpan(port.Span{Name: "op_transfer", Elapsed: 5 * time.Second})
	for _, p := range r.run.Operations {
		if p.Name == "op_transfer" && (p.Timing != "lt_10s" || p.Total != 2) {
			t.Fatal(p)
		}
	}
	r.SetEnabled(false)
	if len(r.run.Operations) != 0 {
		t.Fatal("retained events after revocation")
	}
}

func TestLocalMetricsOnlyExposesNoPublicScrapeRoute(t *testing.T) {
	m := &Metrics{}
	h, err := Relay("", "", "", "", m)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"schema":1,"action":"install","result":"ok","version":"dev","os":"linux","arch":"amd64","timing":"lt_1s"}`
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/events", strings.NewReader(body)))
	if w.Code != 204 {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != 404 {
		t.Fatal("metrics exposed on intake server")
	}
	w = httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(w.Body.String(), `downloader_relay_requests_total{result="aggregate_only"} 1`) {
		t.Fatal(w.Body.String())
	}
}
