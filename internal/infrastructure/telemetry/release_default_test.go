package telemetry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

func TestReleaseDefaultUsesOnlyPackagedCollectorAndHonorsOptOut(t *testing.T) {
	var sent atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { sent.Add(1); w.WriteHeader(204) }))
	defer server.Close()
	oldURL, oldMode := DefaultCollector, ReleaseDefault
	defer func() { DefaultCollector, ReleaseDefault = oldURL, oldMode }()
	DefaultCollector, ReleaseDefault = server.URL, "1"
	env := map[string]string{}
	get := func(key string) string { return env[key] }
	r := NewInteractive(get, "1.0.0-beta.1")
	r.client = server.Client()
	if !r.PendingDefault() || r.Enabled() {
		t.Fatal("TUI must display ON without recording before Enter")
	}
	port.Observe(r.Context(context.Background()), "tui_os", 0, 0, 0)
	r.Finish("tui", 0, false)
	if sent.Load() != 0 || len(r.run.Phases) != 0 {
		t.Fatal("sent or buffered before continuing")
	}
	r.SetEnabled(false)
	if r.PendingDefault() || r.Enabled() {
		t.Fatal("opt-out did not override preselection")
	}
	r = NewInteractive(get, "1.0.0-beta.1")
	r.client = server.Client()
	r.SetEnabled(true)
	r.Finish("tui", 0, false)
	if sent.Load() != 1 {
		t.Fatal("accepted default did not send")
	}
	cli := New(get, "1.0.0-beta.1")
	if !cli.ReleaseDefaultEnabled() {
		t.Fatal("official CLI should default to ON")
	}
	for _, key := range []string{"DO_NOT_TRACK", "REHLDS_TELEMETRY"} {
		env[key] = "1"
		if key == "REHLDS_TELEMETRY" {
			env[key] = "0"
		}
		if x := NewInteractive(get, "1.0.0-beta.1"); x.Available() || x.PendingDefault() {
			t.Fatalf("override ignored: %s", key)
		}
		if x := New(get, "1.0.0-beta.1"); x.Enabled() {
			t.Fatalf("CLI override ignored: %s", key)
		}
		delete(env, key)
	}
	env["REHLDS_TELEMETRY_URL"] = "https://other.invalid/v1/events"
	if x := New(get, "1.0.0-beta.1"); x.Enabled() {
		t.Fatal("runtime custom URL defaulted on")
	}
	if x := NewInteractive(get, "1.0.0-beta.1"); x.PendingDefault() || !x.Available() {
		t.Fatal("runtime custom URL not opt-in only")
	}
	delete(env, "REHLDS_TELEMETRY_URL")
	DefaultCollector = ""
	if x := New(get, "1.0.0-beta.1"); x.Enabled() {
		t.Fatal("without URL must not send")
	}
	DefaultCollector, ReleaseDefault = server.URL, "0"
	if x := New(get, "1.0.0"); x.Enabled() {
		t.Fatal("later release switch ignored")
	}
}
