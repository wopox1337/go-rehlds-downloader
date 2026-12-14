package telemetry

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

func TestConsentAndURL(t *testing.T) {
	env := map[string]string{}
	get := func(key string) string { return env[key] }
	for _, tc := range []struct {
		enabled, dnt, url string
		want              bool
	}{
		{"", "", "https://example.test/v1/events", false},
		{"true", "", "https://example.test/v1/events", false},
		{"1", "1", "https://example.test/v1/events", false},
		{"1", "", "http://example.test/v1/events", false},
		{"1", "", "https://user:pass@example.test/v1/events", false},
		{"1", "", "https://example.test/v1/events?api_secret=x", false},
		{"1", "", "https://example.test/v1/events", true},
	} {
		env["REHLDS_TELEMETRY"], env["REHLDS_TELEMETRY_URL"], env["DO_NOT_TRACK"] = tc.enabled, tc.url, tc.dnt
		if got := New(get, "dev") != nil; got != tc.want {
			t.Fatalf("New(%+v) = %v", tc, got)
		}
	}
	var off *Reporter
	off.Finish("download", 0, false)
	if ctx := context.Background(); off.Context(ctx) != ctx {
		t.Fatal("disabled reporter installed observer")
	}
}

func TestOptInRunAndForwarding(t *testing.T) {
	ga := make(chan map[string]any, 1)
	ym := make(chan string, 5)
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Cookie") != "" {
			t.Error("forwarded private data")
		}
		switch r.URL.Path {
		case "/google":
			if r.URL.Query().Get("measurement_id") != "G-TEST" || r.URL.Query().Get("api_secret") != "google-secret" {
				t.Error("bad GA query")
			}
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			ga <- payload
		case "/yandex":
			if r.URL.Query().Get("tid") != "123" || r.URL.Query().Get("ms") != "yandex-secret" {
				t.Error("bad Metrica credentials")
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			lines := strings.Split(string(body), "\n")
			if len(lines) != 4 {
				t.Errorf("expected 4 hits, got %d", len(lines))
				return
			}
			for _, line := range lines {
				hit, err := url.ParseQuery(line)
				if err != nil || hit.Get("cid") == "" || hit.Get("dl") != scopeURL {
					t.Error("invalid Metrica hit")
				}
				ym <- hit.Get("t") + ":" + hit.Get("ea")
			}
		default:
			t.Errorf("unknown path: %s", r.URL.Path)
		}
		w.WriteHeader(204)
	}))
	defer vendor.Close()
	h := &relay{providers: []provider{
		googleProvider(vendor.Client(), vendor.URL+"/google", "G-TEST", "google-secret"),
		yandexProvider(vendor.Client(), vendor.URL+"/yandex", "123", "yandex-secret"),
	}, slots: make(chan struct{}, 1)}
	collector := httptest.NewTLSServer(h)
	defer collector.Close()
	r := New(func(k string) string {
		return map[string]string{"REHLDS_TELEMETRY": "1", "REHLDS_TELEMETRY_URL": collector.URL}[k]
	}, "1.0.0-beta.1")
	r.client = collector.Client()
	ctx := r.Context(context.Background())
	port.Observe(ctx, "tui_select", time.Millisecond, 0, 0)
	port.Observe(ctx, "tui_select", time.Millisecond, 0, 0)
	port.Observe(ctx, "install_artifacts", time.Second, 2, 1)
	port.Observe(ctx, "/private/path", time.Second, 0, 0)
	r.Finish("tui", 0, false)
	select {
	case payload := <-ga:
		if len(payload["events"].([]any)) != 3 || payload["client_id"] == "" {
			t.Fatalf("bad GA payload: %#v", payload)
		}
		out, _ := json.Marshal(payload)
		if strings.Contains(string(out), "private") || strings.Contains(string(out), "google-secret") {
			t.Fatal("private string in events")
		}
	case <-time.After(time.Second):
		t.Fatal("no GA hit")
	}
	want := map[string]int{"event:downloader_run": 1, "event:downloader_phase": 2}
	select {
	case got := <-ym:
		if got != "pageview:" {
			t.Fatalf("session must start first, got %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("no Metrica pageview")
	}
	for i := 0; i < 3; i++ {
		select {
		case got := <-ym:
			want[got]--
		case <-time.After(time.Second):
			t.Fatal("no Metrica hit")
		}
	}
	for name, left := range want {
		if left != 0 {
			t.Errorf("unexpected count for %s: %d", name, left)
		}
	}

}

func TestRelayRejectsAndBoundsInput(t *testing.T) {
	h, err := Relay("G-TEST", "secret", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, body string
		code               int
	}{
		{"GET", "/healthz", "", 204},
		{"GET", "/v1/events", "", 405},
		{"POST", "/v1/events", "{}", 400},
		{"POST", "/v1/events", `{"schema":1,"private_path":"secret"}`, 400},
		{"POST", "/v1/events", strings.Repeat(" ", 8193) + "{}", 400},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if w.Code != tc.code {
			t.Errorf("%v returned %d", tc, w.Code)
		}
	}
	for _, tc := range [][4]string{{}, {"G-TEST", "", "", ""}, {"", "g", "", ""}, {"", "", "0", "y"}, {"", "", "123", ""}} {
		if _, err := Relay(tc[0], tc[1], tc[2], tc[3]); err == nil {
			t.Errorf("accepted incomplete config %#v", tc)
		}
	}
	r := relay{}
	now := time.Now()
	for i := 0; i < 60; i++ {
		if !r.admit(now) {
			t.Fatal("rejected within budget")
		}
	}
	if r.admit(now) || !r.admit(now.Add(time.Minute)) {
		t.Fatal("rate budget did not reset correctly")
	}
}

func TestRelayMaskedOutcomesAndNoRedirect(t *testing.T) {
	const payload = `{"schema":1,"action":"install","result":"failed","version":"dev","os":"linux","arch":"amd64","timing":"lt_1s"}`
	h := &relay{providers: []provider{func(context.Context, string, Run) bool { return false }}, slots: make(chan struct{}, 1)}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/events", strings.NewReader(payload)))
	if w.Code != 502 {
		t.Fatalf("unexpected status %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/events", strings.NewReader(payload+" {}")))
	if w.Code != 400 {
		t.Fatalf("accepted trailing body (%d)", w.Code)
	}
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirected" {
			t.Error("followed a telemetry redirect")
		}
		http.Redirect(w, r, "/redirected", http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	if post(context.Background(), noRedirectClient(time.Second), redirect.URL, "text/plain", strings.NewReader("test")) {
		t.Fatal("redirect counted as success")
	}
}
