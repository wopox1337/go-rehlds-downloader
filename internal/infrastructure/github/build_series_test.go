package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestBuildSeriesRequiresExactMatchingArchives(t *testing.T) {
	var component entity.Component
	suffixes := []string{"base-linux.tar.gz", "cstrike-linux.tar.gz", "base-windows.zip", "cstrike-windows.zip"}
	for _, suffix := range suffixes {
		component.Sources = append(component.Sources, entity.ComponentSource{
			Kind: Kind, URL: "https://github.com/alliedmodders/amxmodx", BuildSeries: "1.10.0",
			AssetPattern: "amxmodx-1.10.0-git*-" + suffix,
		})
	}
	assets := func(build string) []assetResponse {
		var a []assetResponse
		for _, suffix := range suffixes {
			name := "amxmodx-1.10.0-git" + build + "-" + suffix
			a = append(a, assetResponse{Name: name, Size: 42, Digest: "sha256:test", BrowserDownloadURL: "https://github.com/download/" + name})
		}
		return a
	}
	for _, tc := range []struct {
		name     string
		complete bool
	}{{"highest complete numeric build", true}, {"no complete release", false}} {
		t.Run(tc.name, func(t *testing.T) {
			first := []releaseResponse{
				{TagName: "1.9.0.10000", Assets: assets("10000")},
				{TagName: "1.10.0.1000-testing", Assets: assets("1000")},
				{TagName: "1.10.0.1001", Draft: true, Assets: assets("1001")},
				{TagName: "1.10.0.103", Assets: assets("103")[:3]},
				{TagName: "1.10.0.102", Assets: assets("101")},
			}
			if tc.complete {
				first = append(first, releaseResponse{TagName: "1.10.0.99", Assets: assets("99")})
			}
			first = append(first, make([]releaseResponse, buildSeriesPageSize-len(first))...)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/repos/alliedmodders/amxmodx/releases" || r.URL.Query().Get("per_page") != "100" {
					t.Errorf("wrong endpoint: %s", r.URL)
				}
				var page []releaseResponse
				switch r.URL.Query().Get("page") {
				case "1":
					page = first
				case "2":
					if tc.complete {
						page = []releaseResponse{{TagName: "1.10.0.101", Assets: append(assets("101"), assets("1000")...)}}
					}
				default:
					t.Errorf("unexpected page: %s", r.URL)
				}
				_ = json.NewEncoder(w).Encode(page)
			}))
			defer srv.Close()
			client := &Client{httpClient: srv.Client(), baseURL: srv.URL}
			release, err := client.GetLatestRelease(context.Background(), component, component.Sources[0])
			if !tc.complete {
				if err == nil || !strings.Contains(err.Error(), "no complete GitHub release") {
					t.Fatalf("expected missing release error, got %v", err)
				}
				return
			}
			if err != nil || release.TagName != "1.10.0.101" || len(release.Assets) != 4 {
				t.Fatalf("release=%+v err=%v", release, err)
			}
			for _, asset := range release.Assets {
				suffix, ok := strings.CutPrefix(asset.Name, "amxmodx-1.10.0-git101-")
				if !ok || !slices.Contains(suffixes, suffix) || asset.Digest != "sha256:test" {
					t.Errorf("unexpected asset: %+v", asset)
				}
			}
		})
	}
}
