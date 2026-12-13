package telemetry

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const scopeURL = "https://github.com/wopox1337/go-rehlds-downloader"

var gaID = regexp.MustCompile(`^G-[A-Z0-9]+$`)
var yandexID = regexp.MustCompile(`^[1-9][0-9]{0,15}$`)

type provider func(context.Context, string, Run) bool

type relay struct {
	providers []provider
	mu        sync.Mutex
	window    time.Time
	admitted  int
	slots     chan struct{}
	metrics   *Metrics
}

// Relay receives aggregate run batches and forwards them using server-only secrets.
// Configure each provider as a pair; never silently drop one half of a pair.
func Relay(gaMeasurement, gaSecret, counter, yandexSecret string, metrics ...*Metrics) (http.Handler, error) {
	client := noRedirectClient(3 * time.Second)
	r := &relay{slots: make(chan struct{}, 8)}
	if len(metrics) > 0 {
		r.metrics = metrics[0]
	}
	if gaMeasurement != "" || gaSecret != "" {
		if !gaID.MatchString(gaMeasurement) || gaSecret == "" {
			return nil, errors.New("invalid or incomplete GA4 configuration")
		}
		r.providers = append(r.providers, googleProvider(client, "https://www.google-analytics.com/mp/collect", gaMeasurement, gaSecret))
	}
	if counter != "" || yandexSecret != "" {
		if !yandexID.MatchString(counter) || yandexSecret == "" {
			return nil, errors.New("invalid or incomplete Yandex Metrica configuration")
		}
		r.providers = append(r.providers, yandexProvider(client, "https://mc.yandex.ru/collect", counter, yandexSecret))
	}
	if len(r.providers) == 0 && r.metrics == nil {
		return nil, errors.New("configure at least one analytics provider")
	}
	mux := http.NewServeMux()
	mux.Handle("POST /v1/events", r)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	return mux, nil
}

func (r *relay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	// The body is fixed and tiny; reject unknown keys and trailing data.
	d := json.NewDecoder(http.MaxBytesReader(w, req.Body, 8192))
	d.DisallowUnknownFields()
	var run Run
	if d.Decode(&run) != nil || d.Decode(new(any)) != io.EOF || !run.valid() {
		r.metrics.request("invalid")
		http.Error(w, "invalid telemetry batch", http.StatusBadRequest)
		return
	}
	select {
	case r.slots <- struct{}{}:
		defer func() { <-r.slots }()
	default:
		r.metrics.request("limited")
		http.Error(w, "collector busy", http.StatusTooManyRequests)
		return
	}
	if !r.admit(time.Now()) {
		r.metrics.request("limited")
		http.Error(w, "collector busy", http.StatusTooManyRequests)
		return
	}
	r.metrics.accept(run)
	if len(r.providers) == 0 {
		r.metrics.request("aggregate_only")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		r.metrics.request("internal_failure")
		http.Error(w, "collector unavailable", http.StatusServiceUnavailable)
		return
	}
	// A new random numeric ID per batch, not a persistent installation ID.
	id := strconv.FormatUint(binary.BigEndian.Uint64(raw[:])%8000000000000000000+1000000000000000000, 10)
	// Do not abort upstream delivery when the best-effort CLI deadline expires.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(req.Context()), 8*time.Second)
	defer cancel()
	outcomes := make(chan bool, len(r.providers))
	for _, p := range r.providers {
		go func(p provider) { outcomes <- p(ctx, id, run) }(p)
	}
	ok := true
	for range r.providers {
		if !<-outcomes {
			ok = false
		}
	}
	if !ok {
		r.metrics.request("vendor_failure")
		http.Error(w, "delivery failed", http.StatusBadGateway)
		return
	}
	r.metrics.request("forwarded")
	w.WriteHeader(http.StatusNoContent)
}

func (r *relay) admit(now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if now.Sub(r.window) >= time.Minute {
		r.window, r.admitted = now, 0
	}
	if r.admitted >= 60 {
		return false
	}
	r.admitted++
	return true
}

type event struct {
	Name   string         `json:"name"`
	Params map[string]any `json:"params"`
}

func events(run Run) []event {
	common := func() map[string]any {
		return map[string]any{
			"operation": run.Action, "outcome": run.Result, "release_version": run.Version, "host_os": run.OS, "host_arch": run.Arch,
		}
	}
	first := common()
	first["duration_bucket"] = run.Timing
	out := []event{{"downloader_run", first}}
	for _, p := range run.Phases {
		params := common()
		params["stage"], params["duration_bucket"], params["item_count"], params["failed_count"] = p.Name, p.Timing, p.Total, p.Failed
		out = append(out, event{"downloader_phase", params})
	}
	for _, op := range run.Operations {
		params := common()
		params["stage"], params["duration_bucket"], params["item_count"], params["failed_count"] = op.Name, op.Timing, op.Total, op.Failed
		out = append(out, event{"downloader_operation", params})
	}
	for _, choice := range run.Choices {
		params := common()
		params["component"], params["choice_state"] = choice.Component, choice.State
		out = append(out, event{"downloader_choice", params})
	}
	return out
}

func googleProvider(client *http.Client, endpoint, id, secret string) provider {
	return func(ctx context.Context, session string, run Run) bool {
		rows := events(run)
		sessionID := time.Now().Unix()
		for _, row := range rows {
			row.Params["session_id"] = sessionID
			row.Params["engagement_time_msec"] = 1
		}
		query := url.Values{"measurement_id": {id}, "api_secret": {secret}}
		ok := true
		for len(rows) > 0 {
			n := min(25, len(rows))
			data, err := json.Marshal(map[string]any{"client_id": session, "consent": map[string]string{"ad_user_data": "DENIED", "ad_personalization": "DENIED"}, "events": rows[:n]})
			if err != nil || !post(ctx, client, endpoint+"?"+query.Encode(), "application/json", bytes.NewReader(data)) {
				ok = false
			}
			rows = rows[n:]
		}
		return ok
	}
}

func yandexProvider(client *http.Client, endpoint, id, secret string) provider {
	return func(ctx context.Context, session string, run Run) bool {
		// Start a synthetic Measurement Protocol session; this is not a view
		// of the actual GitHub page or a web visitor.
		newHit := func(kind string) url.Values {
			return url.Values{
				"tid": {id}, "ms": {secret}, "cid": {session}, "t": {kind}, "dl": {scopeURL},
				"et": {strconv.FormatInt(time.Now().Unix(), 10)},
			}
		}
		view := newHit("pageview")
		view.Set("dr", scopeURL)
		view.Set("dt", "Downloader CLI telemetry")
		if !post(ctx, client, endpoint, "application/x-www-form-urlencoded", strings.NewReader(view.Encode())) {
			return false
		}
		// Once the synthetic session exists, bounded workers prevent many
		// category/choice hits from exhausting the shared delivery deadline.
		rows := events(run)
		results := make(chan bool, len(rows))
		var workers sync.WaitGroup
		for i := 0; i < min(4, len(rows)); i++ {
			workers.Add(1)
			go func(offset int) {
				defer workers.Done()
				for j := offset; j < len(rows); j += 4 {
					row := rows[j]
					hit := newHit("event")
					hit.Set("ea", row.Name)
					params, _ := json.Marshal(row.Params)
					hit.Set("params", string(params))
					results <- post(ctx, client, endpoint, "application/x-www-form-urlencoded", strings.NewReader(hit.Encode()))
				}
			}(i)
		}
		workers.Wait()
		close(results)
		ok := true
		for delivered := range results {
			ok = delivered && ok
		}
		return ok
	}
}

func post(ctx context.Context, client *http.Client, url, contentType string, body io.Reader) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, body)
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}
