package telemetry

import (
	"encoding/json"
	"os"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// Available reports whether this build has a configured, allowed collector.
func (r *Reporter) Available() bool { return r != nil && r.url != "" }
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
	r.enabled = on
	if !on {
		r.run.Phases = nil
		r.run.Choices = nil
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
