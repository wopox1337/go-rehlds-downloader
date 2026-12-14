package telemetry

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestReleaseSendsAllEventKindsToBothProviders(t *testing.T) {
	oldMode := ReleaseDefault
	ReleaseDefault = "1"
	ReleaseGA4MeasurementID, ReleaseGA4APISecret = "G-TEST", "test-ga"
	ReleaseMetricaCounterID, ReleaseMetricaSecret = "123", "test-ym"
	t.Cleanup(func() {
		ReleaseDefault = oldMode
		ReleaseGA4MeasurementID, ReleaseGA4APISecret = "", ""
		ReleaseMetricaCounterID, ReleaseMetricaSecret = "", ""
	})
	env := map[string]string{}
	getenv := func(key string) string { return env[key] }
	r := New(getenv, "1.0.1")
	if !r.ReleaseDefaultEnabled() {
		t.Fatal("configured release did not enable diagnostics")
	}
	calls := make(chan map[string]int, 2)
	r.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		received := map[string]int{}
		query := req.URL.Query()
		switch req.URL.Host {
		case "www.google-analytics.com":
			if query.Get("api_secret") != "test-ga" || query.Get("measurement_id") != "G-TEST" {
				t.Error("incorrect GA4 destination")
			}
			var payload struct{ Events []event }
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			for _, row := range payload.Events {
				received[row.Name]++
			}
		case "mc.yandex.ru":
			if query.Get("ms") != "test-ym" || query.Get("tid") != "123" {
				t.Error("incorrect Metrica destination")
			}
			body, err := io.ReadAll(req.Body)
			if err != nil {
				t.Error(err)
			}
			for _, line := range strings.Split(string(body), "\n") {
				hit, err := url.ParseQuery(line)
				if err != nil {
					t.Error(err)
				}
				if hit.Get("t") == "event" {
					received[hit.Get("ea")]++
				}
			}
		default:
			t.Errorf("unexpected destination %s", req.URL.Host)
		}
		calls <- received
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})
	ctx := r.Context(context.Background())
	port.Observe(ctx, "install_artifacts", time.Second, 1, 0)
	r.run.Choices = []Choice{{"reapi", "selected"}}
	r.run.Operations = []Phase{{"op_extract", "lt_1s", 1, 0}}
	r.Finish("download", 0, false)
	if len(calls) != 2 {
		t.Fatalf("got %d provider requests, want 2", len(calls))
	}
	for i := 0; i < 2; i++ {
		received := <-calls
		for _, name := range []string{"downloader_run", "downloader_phase", "downloader_choice", "downloader_operation"} {
			if received[name] != 1 {
				t.Errorf("expected exactly one %s, got %v", name, received)
			}
		}
	}

	interactive := NewInteractive(getenv, "1.0.1")
	if interactive.Enabled() || !interactive.PendingDefault() {
		t.Fatal("TUI must wait for the user to continue")
	}
	env["DO_NOT_TRACK"] = "1"
	if New(getenv, "1.0.1").Available() || NewInteractive(getenv, "1.0.1").Available() {
		t.Fatal("direct delivery ignored DO_NOT_TRACK")
	}
	delete(env, "DO_NOT_TRACK")
	env["REHLDS_TELEMETRY"] = "0"
	if New(getenv, "1.0.1").Available() || NewInteractive(getenv, "1.0.1").Available() {
		t.Fatal("direct delivery ignored the explicit opt-out")
	}
}
