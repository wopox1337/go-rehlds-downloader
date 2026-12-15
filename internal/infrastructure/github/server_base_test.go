package github

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

type baseReleases struct {
	release entity.Release
	tag     string
}

func (f *baseReleases) GetReleaseByTag(_ context.Context, _ entity.Component, src entity.ComponentSource, tag string) (entity.Release, error) {
	if src.URL != goldSrcRepository {
		return entity.Release{}, fmt.Errorf("unexpected source %q", src.URL)
	}
	f.tag = tag
	return f.release, nil
}

func (f *baseReleases) GetLatestRelease(context.Context, entity.Component, entity.ComponentSource) (entity.Release, error) {
	return entity.Release{}, fmt.Errorf("attempted to obtain latest")
}

type baseTransport func(*http.Request) (*http.Response, error)

func (f baseTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestVerifiedSteamLegacyLayers(t *testing.T) {
	ids := []string{"runtime", "engine", "base", "cstrike", "czero"}
	branch, tag := "steam_legacy", "components-steam_legacy"
	index := layerIndex{Version: 1, Branch: branch, Games: []layerGame{{ID: "czero", Components: ids}}}
	release := entity.Release{TagName: tag}
	for i, id := range ids {
		name := "goldsrc-component-" + id + "-windows-x86-steam_legacy.tar.xz"
		digest := strings.Repeat("a", 64)
		entry := layerEntry{ID: id, OS: "windows", Arch: "x86", Asset: name, Size: 4, SHA256: digest}
		if i > 0 {
			entry.Requires = []string{ids[i-1]}
		}
		index.Packages = append(index.Packages, entry)
		release.Assets = append(release.Assets, entity.Asset{Name: name, Size: entry.Size, Digest: "sha256:" + digest, BrowserDownloadURL: goldSrcRepository + "/releases/download/" + tag + "/" + name})
	}
	data, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	url := goldSrcRepository + "/releases/download/" + tag + "/" + layerManifest
	release.Assets = append(release.Assets, entity.Asset{Name: layerManifest, Size: int64(len(data)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data)), BrowserDownloadURL: url})
	target := entity.Target{Platform: entity.OSWin32, Game: entity.Game{ID: "czero"}}
	for _, tc := range []struct {
		name, marker string
		alter        func(*baseReleases, *string)
	}{
		{name: "valid"},
		{name: "corrupt manifest", marker: "SHA-256", alter: func(f *baseReleases, s *string) { *s += "!" }},
		{name: "wrong branch", marker: "unexpected GoldSrc modular release", alter: func(f *baseReleases, s *string) { f.release.TagName = "components-public" }},
		{name: "missing layer", marker: "missing or has invalid", alter: func(f *baseReleases, s *string) { f.release.Assets = f.release.Assets[1:] }},
		{name: "unmatched checksum", marker: "does not match", alter: func(f *baseReleases, s *string) { f.release.Assets[0].Digest = "sha256:" + strings.Repeat("b", 64) }},
		{name: "wrong download URL", marker: "missing or has invalid", alter: func(f *baseReleases, s *string) {
			f.release.Assets[0].BrowserDownloadURL = "https://example.test/spoofed"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &baseReleases{release: entity.Release{TagName: release.TagName, Assets: append([]entity.Asset{}, release.Assets...)}}
			body := string(data)
			if tc.alter != nil {
				tc.alter(fake, &body)
			}
			c := &serverBaseCatalog{releases: fake, http: &http.Client{Transport: baseTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != url {
					t.Fatalf("request for %q, want %q", r.URL, url)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}}
			actual, err := c.Layers(context.Background(), branch, target)
			if fake.tag != tag {
				t.Fatalf("queried tag %q", fake.tag)
			}
			if tc.marker != "" {
				if err == nil || !strings.Contains(err.Error(), tc.marker) || len(actual) > 0 {
					t.Fatalf("layers=%v, error=%v", actual, err)
				}
				return
			}
			if err != nil || len(actual) != len(ids) {
				t.Fatalf("layers=%v, error=%v", actual, err)
			}
			for i, id := range ids {
				if actual[i].Source.Variant != id || actual[i].OS != entity.OSWin32 {
					t.Fatalf("layer %d: %+v", i, actual[i])
				}
			}
		})
	}
}

func TestLayerIndexRejectsUnknownOrderAndTargets(t *testing.T) {
	target := entity.Target{Platform: entity.OSLinux, Game: entity.Game{ID: "dod"}}
	index := layerIndex{Version: 1, Branch: "public", Games: []layerGame{{ID: "dod", Components: []string{"engine", "base", "dod", "runtime"}}}}
	if _, err := planLayers(index, "public", target, nil); err == nil || !strings.Contains(err.Error(), "invalid GoldSrc component order") {
		t.Fatalf("unexpected error %v", err)
	}
	if _, err := planLayers(index, "steam_legacy", target, nil); err == nil || !strings.Contains(err.Error(), "unsupported schema or branch") {
		t.Fatalf("unexpected error %v", err)
	}
	target.Game.ID = "counterfeit"
	if _, err := planLayers(index, "public", target, nil); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("unexpected error %v", err)
	}
}
