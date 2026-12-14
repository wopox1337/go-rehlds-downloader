package telemetry

import (
	"encoding/json"
	"os"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

type traceEvent struct {
	Name     string         `json:"name"`
	Category string         `json:"cat"`
	Kind     string         `json:"ph"`
	Start    int64          `json:"ts"`
	Duration int64          `json:"dur"`
	PID      int            `json:"pid"`
	TID      int            `json:"tid"`
	Args     map[string]int `json:"args"`
}

func traceLane(name string) int {
	switch name {
	case "resolve_artifacts", "tui_preview", "download_artifacts", "install_artifacts":
		return 1
	}
	return 2
}

func writeTrace(path string, events []traceEvent) error {
	data, err := json.Marshal(struct {
		Events []traceEvent `json:"traceEvents"`
	}{events})
	if err != nil {
		return err
	}
	// Never overwrite an existing report or follow an existing destination link.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err = file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return err
	}
	return file.Close()
}

// These are the only detailed operation names recorded in local traces.
func operation(s string) bool {
	return oneOf(s, "op_release_source", "op_release_cache", "op_release_cache_hit", "op_release_cache_stale",
		"op_github_latest", "op_github_pinned", "op_direct_probe", "op_asset_stage",
		"op_transfer", "op_http_headers", "op_transfer_body", "op_asset_promote",
		"op_apply_plan", "op_extract", "op_patch", "op_copy", "op_move", "op_create_dir", "op_delete")
}

func (r *Reporter) recordSpan(s port.Span) {
	if !operation(s.Name) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	failed := 0
	if s.Failed {
		failed = 1
	}
	if r.tracePath != "" && len(r.trace) < 2048 {
		args := map[string]int{"failed": failed}
		if s.Cancelled {
			args["cancelled"] = 1
		}
		r.trace = append(r.trace, traceEvent{Name: s.Name, Category: "operation", Kind: "X",
			Start: max(0, s.Started.Sub(r.start).Microseconds()), Duration: max(1, s.Elapsed.Microseconds()), PID: 1, TID: s.Lane, Args: args})
	}
}
