package telemetry

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

func TestLocalTraceOptIn(t *testing.T) {
	t.Setenv("REHLDS_TRACE_FILE", "")
	t.Setenv("REHLDS_TELEMETRY", "1")
	t.Setenv("REHLDS_TELEMETRY_URL", "https://example.invalid")
	ctx := context.Background()
	r := New(os.Getenv)
	if r != nil || r.Context(ctx) != ctx {
		t.Fatal("reporter must stay off without a local trace path")
	}
	r.Finish("download", 0, false)
}

func TestLocalTraceContainsOnlyKnownStages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trace.json")
	t.Setenv("REHLDS_TRACE_FILE", path)
	r := New(os.Getenv)
	ctx := r.Context(context.Background())
	ctx, finish := port.BeginSpan(ctx, "op_transfer", true)
	_, finishChild := port.BeginSpan(ctx, "op_transfer_body", false)
	finishChild(nil)
	finish(nil)
	port.Observe(ctx, "resolve_artifacts", time.Millisecond, 1, 0)
	port.Observe(ctx, "private/data", time.Millisecond, 1, 0)
	r.Finish("download", 3, true)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var trace struct {
		Events []traceEvent `json:"traceEvents"`
	}
	if err := json.Unmarshal(data, &trace); err != nil {
		t.Fatal(err)
	}
	if len(trace.Events) != 4 {
		t.Fatalf("got %d events, want 4", len(trace.Events))
	}
	for i, name := range []string{"op_transfer_body", "op_transfer", "resolve_artifacts", "download"} {
		if trace.Events[i].Name != name {
			t.Fatalf("event %d = %q, want %q", i, trace.Events[i].Name, name)
		}
	}
	if trace.Events[0].TID != trace.Events[1].TID || trace.Events[3].Args["exit_code"] != 3 ||
		trace.Events[3].Args["cancelled"] != 1 {
		t.Fatalf("unexpected trace: %+v", trace)
	}
	if err := writeTrace(path, nil); !os.IsExist(err) {
		t.Fatalf("existing file was not protected: %v", err)
	}
}
