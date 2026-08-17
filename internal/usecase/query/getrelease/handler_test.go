package getrelease

import (
	"context"
	"errors"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// recordingRepo captures the source handed to the repository so tests can
// assert which source the handler selected.
type recordingRepo struct {
	got entity.ComponentSource
	err error
}

func (r *recordingRepo) GetLatestRelease(ctx context.Context, component entity.Component, source entity.ComponentSource) (entity.Release, error) {
	r.got = source
	if r.err != nil {
		return entity.Release{}, r.err
	}
	return entity.Release{TagName: "v1", Assets: []entity.Asset{{Name: "x.zip"}}}, nil
}

func (r *recordingRepo) GetReleaseByTag(_ context.Context, _ entity.Component, source entity.ComponentSource, _ string) (entity.Release, error) {
	return r.GetLatestRelease(nil, entity.Component{}, source)
}

func TestHandler_SelectsExplicitSource(t *testing.T) {
	repo := &recordingRepo{}
	h := NewHandler(repo)

	comp := entity.Component{ID: "amxmodx", Name: "AMX Mod X"}
	src := entity.ComponentSource{OS: entity.OSLinux, Variant: "base", URL: "https://example.com/base", AssetPattern: "*base*.zip"}

	rel, err := h.Handle(context.Background(), Query{Component: comp, Source: src})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if rel.TagName != "v1" {
		t.Errorf("release tag = %q, want v1", rel.TagName)
	}
	if repo.got.URL != src.URL {
		t.Errorf("repo received source %q, want %q", repo.got.URL, src.URL)
	}
	if repo.got.AssetPattern != "*base*.zip" {
		t.Errorf("repo received asset pattern %q, want %q", repo.got.AssetPattern, "*base*.zip")
	}
}

func TestHandler_SelectsSourceByTargetOS(t *testing.T) {
	repo := &recordingRepo{}
	h := NewHandler(repo)

	comp := entity.Component{
		ID:   "amxmodx",
		Name: "AMX Mod X",
		Sources: []entity.ComponentSource{
			{OS: entity.OSLinux, Variant: "base", URL: "https://example.com/base-linux"},
			{OS: entity.OSWin32, Variant: "base", URL: "https://example.com/base-win"},
		},
	}

	rel, err := h.Handle(context.Background(), Query{Component: comp, TargetOS: entity.OSWin32})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if rel.TagName != "v1" {
		t.Errorf("release tag = %q, want v1", rel.TagName)
	}
	if repo.got.URL != "https://example.com/base-win" {
		t.Errorf("repo received source %q, want the windows source", repo.got.URL)
	}
}

func TestHandler_NoActiveSourceErrors(t *testing.T) {
	repo := &recordingRepo{}
	h := NewHandler(repo)

	comp := entity.Component{ID: "ghost", Name: "Ghost"}
	_, err := h.Handle(context.Background(), Query{Component: comp, TargetOS: entity.OSLinux})
	if err == nil {
		t.Fatal("expected an error for a component without sources")
	}
}

func TestHandler_PropagatesRepoError(t *testing.T) {
	repo := &recordingRepo{err: errors.New("rate limited")}
	h := NewHandler(repo)

	comp := entity.Component{ID: "rehlds", Name: "ReHLDS", Sources: []entity.ComponentSource{{URL: "https://example.com/rehlds"}}}
	_, err := h.Handle(context.Background(), Query{Component: comp})
	if err == nil {
		t.Fatal("expected an error from the repository")
	}
}
