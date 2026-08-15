package config

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func withRemoteClient(t *testing.T, client *http.Client) {
	t.Helper()
	old := catalogHTTPClient
	catalogHTTPClient = client
	t.Cleanup(func() { catalogHTTPClient = old })
}

func cacheFilePath(t *testing.T) string {
	t.Helper()
	return t.TempDir() + "/catalog-cache.json"
}

// tlsServer starts an HTTPS test server whose cert is trusted by the returned
// client (which also carries the production redirect/timeout policy).
func tlsServer(t *testing.T, handler http.Handler) (url string, client *http.Client) {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	c := srv.Client()
	c.CheckRedirect = catalogHTTPClient.CheckRedirect
	c.Timeout = catalogHTTPClient.Timeout
	return srv.URL, c
}

func TestLoadRemoteCatalogSuccess(t *testing.T) {
	srvURL, client := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, sampleSecondaryCatalog)
	}))
	withRemoteClient(t, client)

	cat, err := loadRemoteCatalogAt(srvURL+"/components.yaml", time.Hour, false, cacheFilePath(t))
	if err != nil {
		t.Fatalf("loadRemoteCatalogAt: %v", err)
	}
	if cat.SourceKind != entity.CatalogSourceRemote {
		t.Errorf("SourceKind = %q, want remote", cat.SourceKind)
	}
	if cat.ID != "csdm" || len(cat.Components) != 1 || cat.Components[0].ID != "csdm_mod" {
		t.Errorf("catalog = %+v", cat)
	}
}

func TestLoadRemoteCatalogCachesWithinTTL(t *testing.T) {
	var requests int
	srvURL, client := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		fmt.Fprint(w, sampleSecondaryCatalog)
	}))
	withRemoteClient(t, client)
	cachePath := cacheFilePath(t)

	for i := 0; i < 2; i++ {
		if _, err := loadRemoteCatalogAt(srvURL+"/components.yaml", time.Hour, false, cachePath); err != nil {
			t.Fatalf("load #%d: %v", i, err)
		}
	}
	if requests != 1 {
		t.Errorf("server requests = %d, want 1 (second load served from cache)", requests)
	}
}

func TestLoadRemoteCatalogForceRefreshBypassesCache(t *testing.T) {
	var requests int
	srvURL, client := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		fmt.Fprint(w, sampleSecondaryCatalog)
	}))
	withRemoteClient(t, client)
	cachePath := cacheFilePath(t)

	if _, err := loadRemoteCatalogAt(srvURL+"/components.yaml", time.Hour, false, cachePath); err != nil {
		t.Fatalf("initial load: %v", err)
	}
	if _, err := loadRemoteCatalogAt(srvURL+"/components.yaml", time.Hour, true, cachePath); err != nil {
		t.Fatalf("refresh load: %v", err)
	}
	if requests != 2 {
		t.Errorf("server requests = %d, want 2 (--refresh bypasses cache)", requests)
	}
}

func TestLoadRemoteCatalogStaleFallbackOnNetworkFailure(t *testing.T) {
	srvURL, client := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, sampleSecondaryCatalog)
	}))
	cachePath := cacheFilePath(t)

	withRemoteClient(t, client)
	if _, err := loadRemoteCatalogAt(srvURL+"/components.yaml", time.Hour, false, cachePath); err != nil {
		t.Fatalf("seed load: %v", err)
	}

	// Expire the cache entry manually, then take the server down.
	entries := loadCatalogCache(cachePath)
	key := srvURL + "/components.yaml"
	e := entries[key]
	e.FetchedAt = time.Now().Add(-2 * time.Hour)
	entries[key] = e
	if err := persistCatalogCache(cachePath, entries); err != nil {
		t.Fatalf("persist backdated cache: %v", err)
	}

	cat, err := loadRemoteCatalogAt(key, time.Hour, false, cachePath)
	if err != nil {
		t.Fatalf("expected stale-cache fallback, got error: %v", err)
	}
	if cat.ID != "csdm" {
		t.Errorf("stale catalog id = %q, want csdm", cat.ID)
	}
}

func TestLoadRemoteCatalogDistinguishesFetchFromInvalid(t *testing.T) {
	// Network failure: server returns 500 — an ErrRemoteCatalogFetch.
	srvURL, client := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	withRemoteClient(t, client)

	_, err := loadRemoteCatalogAt(srvURL+"/components.yaml", time.Hour, false, cacheFilePath(t))
	if !errors.Is(err, entity.ErrRemoteCatalogFetch) {
		t.Fatalf("err = %v, want ErrRemoteCatalogFetch", err)
	}
	if errors.Is(err, entity.ErrInvalidCatalog) {
		t.Fatalf("network failure must not classify as an invalid catalog")
	}
}

func TestLoadRemoteCatalogRejectsInvalidYAML(t *testing.T) {
	srvURL, client := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "components: [this is not valid yaml: :::")
	}))
	withRemoteClient(t, client)

	_, err := loadRemoteCatalogAt(srvURL+"/components.yaml", time.Hour, false, cacheFilePath(t))
	if !errors.Is(err, entity.ErrInvalidCatalog) {
		t.Fatalf("err = %v, want ErrInvalidCatalog", err)
	}
	if errors.Is(err, entity.ErrRemoteCatalogFetch) {
		t.Fatalf("schema failure must not classify as a network failure")
	}
}

func TestLoadRemoteCatalogRejectsOversizedBody(t *testing.T) {
	srvURL, client := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write(make([]byte, maxRemoteCatalogBytes+64))
	}))
	withRemoteClient(t, client)

	_, err := loadRemoteCatalogAt(srvURL+"/components.yaml", time.Hour, false, cacheFilePath(t))
	if !errors.Is(err, entity.ErrRemoteCatalogTooLarge) {
		t.Fatalf("err = %v, want ErrRemoteCatalogTooLarge", err)
	}
}

func TestLoadRemoteCatalogRejectsDowngradeRedirect(t *testing.T) {
	// A plain-HTTP server that the HTTPS catalog redirects to.
	downgrade := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, sampleSecondaryCatalog)
	}))
	t.Cleanup(downgrade.Close)

	srvURL, client := tlsServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, downgrade.URL, http.StatusFound)
	}))
	withRemoteClient(t, client)

	_, err := loadRemoteCatalogAt(srvURL+"/components.yaml", time.Hour, false, cacheFilePath(t))
	if !errors.Is(err, entity.ErrRemoteCatalogFetch) {
		t.Fatalf("err = %v, want ErrRemoteCatalogFetch", err)
	}
	if !strings.Contains(err.Error(), "https") {
		t.Errorf("error must mention the https restriction, got %q", err)
	}
}
