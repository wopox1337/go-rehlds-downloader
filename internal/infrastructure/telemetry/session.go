package telemetry

import (
	"encoding/json"
	"os"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// Available reports whether this build has a configured, allowed destination.
func (r *Reporter) Available() bool { return r != nil && (r.direct || r.url != "") }
func (r *Reporter) Enabled() bool {
	if !r.Available() {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.enabled
}

// SetEnabled applies only to this run. Explicit revocation also discards any
// buffered remote events. An explicitly requested local trace is independent.
func (r *Reporter) SetEnabled(on bool) {
	if !r.Available() {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pendingDefault = false
	r.enabled = on
	if !on {
		r.run.Phases = nil
		r.run.Choices = nil
		r.run.Operations = nil
	}
}

type Choice struct {
	Component string `json:"component"`
	State     string `json:"state"`
}

func builtIn(s string) bool {
	return oneOf(s, "rehlds", "regamedll", "regamedll_bots", "metamod_r", "reapi", "resemiclip", "reunion", "rechecker", "amxmodx")
}

func validChoices(choices []Choice) bool {
	if len(choices) > 9 {
		return false
	}
	seen := map[string]bool{}
	for _, c := range choices {
		if !builtIn(c.Component) || !oneOf(c.State, "offered", "selected", "not_selected") || seen[c.Component] {
			return false
		}
		seen[c.Component] = true
	}
	return true
}

func (r *Reporter) observeChoices(in []port.Choice) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.enabled {
		return
	}
	out := make([]Choice, 0, 9)
	seen := map[string]bool{}
	for _, c := range in {
		if !builtIn(c.ID) || seen[c.ID] || !oneOf(c.State, "offered", "selected", "not_selected") {
			continue
		}
		seen[c.ID] = true
		out = append(out, Choice{c.ID, c.State})
	}
	r.run.Choices = out
}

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

// These are the only detailed operation names accepted by receiver and sender.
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
	if !r.enabled || s.Cancelled {
		return
	}
	// Keep detailed operations separate so they cannot crowd the journey and
	// top-level stage counters out of the envelope.
	for i := range r.run.Operations {
		p := &r.run.Operations[i]
		if p.Name == s.Name {
			p.Total = clamp(p.Total + 1)
			p.Failed = clamp(p.Failed + failed)
			if bucketRank(timing(s.Elapsed)) > bucketRank(p.Timing) {
				p.Timing = timing(s.Elapsed)
			}
			return
		}
	}
	r.run.Operations = append(r.run.Operations, Phase{s.Name, timing(s.Elapsed), 1, failed})
}

func bucketRank(s string) int {
	switch s {
	case "lt_100ms":
		return 1
	case "lt_1s":
		return 2
	case "lt_10s":
		return 3
	case "lt_1m":
		return 4
	case "gte_1m":
		return 5
	}
	return 0
}

func validOperations(ps []Phase) bool {
	if len(ps) > 19 {
		return false
	}
	seen := map[string]bool{}
	for _, p := range ps {
		if !operation(p.Name) || seen[p.Name] || !isTiming(p.Timing) || p.Total < 1 || p.Total > 100 || p.Failed < 0 || p.Failed > p.Total {
			return false
		}
		seen[p.Name] = true
	}
	return true
}

// PendingDefault indicates that the welcome screen should show ON before
// any remote events are recorded or sent for a defaulted TUI run.
func (r *Reporter) PendingDefault() bool {
	if !r.Available() {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pendingDefault
}

// ReleaseDefaultEnabled is used by the CLI to disclose default collection on stderr.
func (r *Reporter) ReleaseDefaultEnabled() bool {
	return r != nil && r.releaseDefault && r.Enabled()
}
