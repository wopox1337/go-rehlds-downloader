package getplan

import (
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

const serverBaseRepository = "https://github.com/hlds-run/goldsrc-builds"

func resolveServerBase(component entity.Component, src entity.ComponentSource, platform entity.OS, game entity.Game, version string, release entity.Release) (entity.Artifact, error) {
	if version == "" {
		version = "public"
	}
	tag := component.ResolveReleaseTag(version)
	if src.URL != serverBaseRepository || (tag != "public" && tag != "steam_legacy") || release.TagName != tag {
		return entity.Artifact{}, fmt.Errorf("unexpected GoldSrc release repository or tag for %s", version)
	}
	osName := string(platform)
	if platform == entity.OSWin32 {
		osName = "windows"
	}
	suffix := ""
	if tag == "steam_legacy" {
		suffix = "-steam_legacy"
	}
	name := fmt.Sprintf("goldsrc-hlds-%s-%s-x86%s.tar.xz", game.ID, osName, suffix)
	asset, ok := release.SelectAsset(name)
	if !ok || asset.Name != name {
		return entity.Artifact{}, fmt.Errorf("GoldSrc archive %s is not published in the %s release: %w", name, tag, entity.ErrNoBinaryAsset)
	}
	digest, prefix := strings.CutPrefix(asset.Digest, "sha256:")
	bytes, err := hex.DecodeString(digest)
	if asset.Size <= 0 || asset.Size > 2<<30 || !prefix || err != nil || len(bytes) != 32 ||
		asset.BrowserDownloadURL != serverBaseRepository+"/releases/download/"+tag+"/"+name {
		return entity.Artifact{}, fmt.Errorf("GoldSrc archive %s lacks valid release metadata or a SHA-256 digest", name)
	}
	return entity.Artifact{Source: src, Name: name, URL: asset.BrowserDownloadURL, Size: asset.Size, Digest: asset.Digest, Version: tag, OS: platform}, nil
}
