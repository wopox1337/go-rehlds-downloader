package telemetry

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

func TestInteractiveChoiceRevocationAndLocalTrace(t *testing.T) {
	batches := make(chan Run, 3)
	h := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var run Run
		if err := json.NewDecoder(r.Body).Decode(&run); err != nil {
			t.Error(err)
		}
		batches <- run
		w.WriteHeader(204)
	}))
	defer h.Close()
	path := filepath.Join(t.TempDir(), "trace.json")
	env := map[string]string{"REHLDS_TELEMETRY_URL": h.URL, "REHLDS_TRACE_FILE": path}
	get := func(k string) string { return env[k] }
	r := NewInteractive(get, "1.0.0-beta.1")
	r.client = h.Client()
	ctx := r.Context(context.Background())
	if !r.Available() || r.Enabled() {
		t.Fatal("consent must be off by default")
	}
	port.Observe(ctx, "tui_confirm", 0, 1, 1)
	r.SetEnabled(true)
	port.Observe(ctx, "tui_os", 0, 0, 0)
	r.SetEnabled(false)
	r.Finish("tui", 0, false)
	if len(batches) != 0 {
		t.Fatal("sent despite revocation")
	}
	b, _ := os.ReadFile(path)
	var file struct {
		Events []traceEvent `json:"traceEvents"`
	}
	if err := json.Unmarshal(b, &file); err != nil || len(file.Events) != 3 {
		t.Fatalf("trace: %s (%v)", b, err)
	}
	r.SetEnabled(true)
	port.Observe(ctx, "extract_error", time.Millisecond, 1, 1)
	port.Observe(ctx, "extract_error", time.Millisecond, 1, 1)
	port.ObserveChoices(ctx, []port.Choice{{ID: "rehlds", State: "selected"}, {ID: "amxmodx", State: "not_selected"}, {ID: "private:custom", State: "selected"}, {ID: "rehlds", State: "not_selected"}})
	r.Finish("tui", 0, false)
	select {
	case got := <-batches:
		if !got.valid() || len(got.Choices) != 2 || len(got.Phases) != 1 || got.Phases[0].Failed != 2 {
			t.Fatalf("%+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("batch not delivered")
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(b) {
		t.Fatal("overwrote an existing local trace")
	}
	env["DO_NOT_TRACK"] = "1"
	if disabled := NewInteractive(get, "dev"); disabled.Available() || disabled.Enabled() {
		t.Fatal("DNT override ignored")
	}
}

func TestGA4ChunksChoicesAndRejectsUnknownIDs(t *testing.T) {
	run := Run{Schema: 1, Action: "tui", Result: "ok", Version: "dev", OS: "linux", Arch: "amd64", Timing: "lt_100ms", Choices: []Choice{{"reapi", "offered"}}}
	for i := 0; i < maxPhases; i++ {
		run.Phases = append(run.Phases, Phase{"tui_os", "lt_100ms", 0, 0})
	}
	got := make(chan int, 4)
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p struct{ Events []event }
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Error(err)
		}
		got <- len(p.Events)
		w.WriteHeader(204)
	}))
	defer h.Close()
	if !googleProvider(h.Client(), h.URL, "G-TEST", "secret")(context.Background(), "123", run) {
		t.Fatal("relay failed")
	}
	if len(got) != 2 || <-got != 25 || <-got != 7 {
		t.Fatal("GA4 batches not limited to 25")
	}
	run.Choices = []Choice{{"custom:private", "selected"}}
	if run.valid() {
		t.Fatal("accepted private component ID")
	}
	run.Choices = []Choice{{"reapi", "selected"}, {"reapi", "offered"}}
	if run.valid() {
		t.Fatal("accepted duplicate component ID")
	}
}
