package getplan

import (
	"context"
	"strings"
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestServerBaseReleaseSelection(t *testing.T) {
	for _, tc := range []struct {
		version, tag, name string
		os                 entity.OS
	}{
		{"", "public", "goldsrc-hlds-valve-linux-x86.tar.xz", entity.OSLinux},
		{"steam_legacy", "steam_legacy", "goldsrc-hlds-valve-windows-x86-steam_legacy.tar.xz", entity.OSWin32},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			base := entity.Component{ID: "hlds", Kind: entity.ComponentServerBase,
				Sources:  []entity.ComponentSource{{URL: serverBaseRepository, OS: tc.os}},
				Versions: entity.ComponentVersions{{Version: "public", Tag: "public"}, {Version: "steam_legacy", Tag: "steam_legacy"}}}
			asset := entity.Asset{Name: tc.name, Size: 123, BrowserDownloadURL: serverBaseRepository + "/releases/download/" + tc.tag + "/" + tc.name, Digest: "sha256:" + strings.Repeat("a", 64)}
			repo := &fakeRepo{release: entity.Release{TagName: tc.tag, Assets: []entity.Asset{asset}}}
			addon := entity.Component{ID: "addon", Sources: []entity.ComponentSource{{URL: "https://example.test/addon", AssetPattern: "*.tar.xz"}}}
			h, _ := newResolvedHandler(repo, []entity.Component{base, addon})
			requirements := []entity.VersionRequirement{{ID: "addon"}, {ID: "hlds", Version: tc.version}}
			q := Query{Requirements: requirements, TargetGame: entity.Game{ID: "valve"}, TargetOS: tc.os}
			p, err := h.Handle(context.Background(), q)
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Components) != 2 || p.Components[0].Component.ID != "hlds" {
				t.Fatalf("base not first: %+v", p.Components)
			}
			archives := p.Components[0].Artifacts
			if len(archives) != 1 || archives[0].Name != tc.name || archives[0].Digest != asset.Digest {
				t.Fatalf("wanted verified exact asset, plan = %+v", p.Components[0])
			}
			repo.release.Assets[0].Digest = ""
			p, err = h.Handle(context.Background(), q)
			if err != nil || len(p.Components[0].Artifacts) != 0 || len(p.Components[0].Failures) != 1 {
				t.Fatalf("missing SHA-256 accepted: %+v, %v", p, err)
			}
			q.TargetOS = ""
			if _, err = h.Handle(context.Background(), q); err == nil {
				t.Fatal("accepted all OSes for HLDS")
			}
		})
	}
}
