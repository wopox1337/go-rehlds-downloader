package source

import (
	"context"
	"errors"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// fakeProvider is a configurable ReleaseProvider for resolver tests.
type fakeProvider struct {
	kind    entity.SourceKind
	release entity.Release
	err     error
	calls   []entity.ComponentSource
}

func (f *fakeProvider) Kind() entity.SourceKind { return f.kind }

func (f *fakeProvider) GetLatestRelease(_ context.Context, _ entity.Component, source entity.ComponentSource) (entity.Release, error) {
	f.calls = append(f.calls, source)
	return f.release, f.err
}

func (f *fakeProvider) GetReleaseByTag(_ context.Context, _ entity.Component, source entity.ComponentSource, _ string) (entity.Release, error) {
	f.calls = append(f.calls, source)
	return f.release, f.err
}

var _ port.ReleaseProvider = (*fakeProvider)(nil)

func TestResolver_KindDrivenDispatch(t *testing.T) {
	resolver := NewResolver()
	github := &fakeProvider{kind: entity.SourceKind("github"), release: entity.Release{TagName: "v1"}}
	http := &fakeProvider{kind: entity.SourceKind("http"), release: entity.Release{TagName: "direct"}}
	resolver.Register(github)
	resolver.Register(http)

	comp := entity.Component{ID: "rehlds", Name: "ReHLDS"}
	src := entity.ComponentSource{Kind: entity.SourceKind("github"), URL: "https://github.com/rehlds/ReHLDS"}

	rel, err := resolver.GetLatestRelease(context.Background(), comp, src)
	if err != nil {
		t.Fatalf("GetLatestRelease: %v", err)
	}
	if rel.TagName != "v1" {
		t.Errorf("tag = %q, want the github provider result", rel.TagName)
	}
	if len(github.calls) != 1 || len(http.calls) != 0 {
		t.Errorf("github/http provider calls = %d/%d, want 1/0", len(github.calls), len(http.calls))
	}
}

func TestResolver_UntypedSourceFallsBackToURLClassification(t *testing.T) {
	resolver := NewResolver()
	github := &fakeProvider{kind: entity.SourceKind("github"), release: entity.Release{TagName: "v1"}}
	http := &fakeProvider{kind: entity.SourceKind("http"), release: entity.Release{TagName: "direct"}}
	resolver.Register(github)
	resolver.Register(http)

	comp := entity.Component{ID: "amxmodx", Name: "AMX Mod X"}

	t.Run("github URL", func(t *testing.T) {
		src := entity.ComponentSource{URL: "https://github.com/rehlds/Metamod-R"}
		rel, err := resolver.GetLatestRelease(context.Background(), comp, src)
		if err != nil {
			t.Fatalf("GetLatestRelease: %v", err)
		}
		if rel.TagName != "v1" {
			t.Errorf("tag = %q, want the github provider result", rel.TagName)
		}
		if len(github.calls) != 1 {
			t.Errorf("github provider calls = %d, want 1", len(github.calls))
		}
	})

	t.Run("direct URL", func(t *testing.T) {
		src := entity.ComponentSource{URL: "https://example.com/amxmodx-latest-base-linux.tar.gz"}
		rel, err := resolver.GetLatestRelease(context.Background(), comp, src)
		if err != nil {
			t.Fatalf("GetLatestRelease: %v", err)
		}
		if rel.TagName != "direct" {
			t.Errorf("tag = %q, want the direct provider result", rel.TagName)
		}
		if len(http.calls) != 1 {
			t.Errorf("http provider calls = %d, want 1", len(http.calls))
		}
	})
}

func TestResolver_UnknownKindErrors(t *testing.T) {
	resolver := NewResolver()
	resolver.Register(&fakeProvider{kind: entity.SourceKind("github")})

	comp := entity.Component{ID: "custom", Name: "Custom"}
	src := entity.ComponentSource{Kind: entity.SourceKind("gitlab"), URL: "https://gitlab.com/owner/repo"}
	_, err := resolver.GetLatestRelease(context.Background(), comp, src)
	if err == nil {
		t.Fatal("expected an error for an unregistered source kind")
	}
}

func TestResolver_EmptyURLErrors(t *testing.T) {
	resolver := NewResolver()
	resolver.Register(&fakeProvider{kind: entity.SourceKind("http")})

	comp := entity.Component{ID: "rehlds", Name: "ReHLDS"}
	_, err := resolver.GetLatestRelease(context.Background(), comp, entity.ComponentSource{Kind: entity.SourceKind("http")})
	if err == nil {
		t.Fatal("expected an error for an empty source URL")
	}
}

func TestResolver_PropagatesProviderError(t *testing.T) {
	boom := errors.New("rate limited")
	resolver := NewResolver()
	resolver.Register(&fakeProvider{kind: entity.SourceKind("github"), err: boom})

	comp := entity.Component{ID: "rehlds", Name: "ReHLDS"}
	src := entity.ComponentSource{Kind: entity.SourceKind("github"), URL: "https://github.com/rehlds/ReHLDS"}
	_, err := resolver.GetLatestRelease(context.Background(), comp, src)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the provider error", err)
	}
}

func TestResolver_RegisterReplacesProvider(t *testing.T) {
	resolver := NewResolver()
	first := &fakeProvider{kind: entity.SourceKind("github"), release: entity.Release{TagName: "first"}}
	second := &fakeProvider{kind: entity.SourceKind("github"), release: entity.Release{TagName: "second"}}
	resolver.Register(first)
	resolver.Register(second)

	comp := entity.Component{ID: "rehlds", Name: "ReHLDS"}
	src := entity.ComponentSource{Kind: entity.SourceKind("github"), URL: "https://github.com/rehlds/ReHLDS"}
	rel, err := resolver.GetLatestRelease(context.Background(), comp, src)
	if err != nil {
		t.Fatalf("GetLatestRelease: %v", err)
	}
	if rel.TagName != "second" {
		t.Errorf("tag = %q, want the latest registered provider result", rel.TagName)
	}
	if len(first.calls) != 0 {
		t.Errorf("replaced provider calls = %d, want 0", len(first.calls))
	}
}

func TestDirectClient_Kind(t *testing.T) {
	if got := NewDirectClient().Kind(); got != DirectKind {
		t.Errorf("DirectClient.Kind() = %q, want %q", got, DirectKind)
	}
}

func TestDirectClient_GetReleaseByTag_AlwaysErrors(t *testing.T) {
	d := NewDirectClient()
	comp := entity.Component{ID: "amxmodx", Name: "AMX Mod X"}
	src := entity.ComponentSource{URL: "https://example.com/amxmodx.zip"}

	_, err := d.GetReleaseByTag(context.Background(), comp, src, "1.10.0")
	if err == nil {
		t.Fatal("expected an error when requesting a tag from a direct source")
	}
	if !errors.Is(err, entity.ErrVersionNotFound) {
		t.Errorf("err = %v, want ErrVersionNotFound", err)
	}
}

func TestDirectClient_GetReleaseByTag_EmptyTagAlsoErrors(t *testing.T) {
	d := NewDirectClient()
	comp := entity.Component{ID: "bots", Name: "Bots"}
	src := entity.ComponentSource{URL: "https://example.com/bots.zip"}

	_, err := d.GetReleaseByTag(context.Background(), comp, src, "")
	if err == nil {
		t.Fatal("expected an error for empty tag on a direct source")
	}
}

func TestClassifyURL(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want entity.SourceKind
	}{
		{"github repository", "https://github.com/rehlds/ReHLDS", entity.SourceKind("github")},
		{"github enterprise subdomain", "https://corp.github.com/owner/repo", entity.SourceKind("github")},
		{"direct http", "https://example.com/archive.zip", DirectKind},
		{"raw githubusercontent", "https://raw.githubusercontent.com/rehlds/ReGameDLL_CS/master/regamedll/extra/zBot/bot_profiles.zip", DirectKind},
		{"non-http scheme", "file:///tmp/archive.zip", DirectKind},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classifyURL(tt.url); got != tt.want {
				t.Errorf("classifyURL(%q) = %q, want %q", tt.url, got, tt.want)
			}
		})
	}
}
