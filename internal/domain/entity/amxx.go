package entity

import (
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

const officialAMXXRepository = "https://github.com/alliedmodders/amxmodx"

// VerifiedAMXXLifetime bounds both cached metadata and locally retained bytes.
const VerifiedAMXXLifetime = 7 * 24 * time.Hour

var (
	ErrGitHubRateLimited = errors.New("GitHub API rate limited")
	ErrGitHubTransient   = errors.New("GitHub API temporarily unavailable")
	ErrAssetTransient    = errors.New("release asset temporarily unavailable")
)

// OfficialAMXXSource excludes external catalogs and custom archives.
func OfficialAMXXSource(c Component, s ComponentSource) bool {
	return c.ID == "amxmodx" && c.CatalogID == "" && s.Kind == "github" && s.URL == officialAMXXRepository && s.BuildSeries == "1.10.0" && s.SHA256 == ""
}

// VerifyAMXXArtifact accepts only canonical official release metadata. With a
// required digest, missing upstream hashes never become trusted cache entries.
func VerifyAMXXArtifact(a Artifact, requireDigest bool) bool {
	build, ok := strings.CutPrefix(a.Version, "1.10.0.")
	if !ok || build == "" || strings.ContainsFunc(build, func(r rune) bool { return r < '0' || r > '9' }) {
		return false
	}
	var platform string
	switch a.Source.OS {
	case OSLinux:
		platform = "linux.tar.gz"
	case OSWin32:
		platform = "windows.zip"
	default:
		return false
	}
	if a.OS != a.Source.OS || (a.Source.Variant != "base" && a.Source.Variant != "cstrike") {
		return false
	}
	name := "amxmodx-1.10.0-git" + build + "-" + a.Source.Variant + "-" + platform
	if a.Name != name || a.URL != officialAMXXRepository+"/releases/download/"+a.Version+"/"+name || a.Size <= 0 || a.Size > 32<<20 {
		return false
	}
	if a.Digest == "" {
		return !requireDigest
	}
	sum, ok := strings.CutPrefix(a.Digest, "sha256:")
	data, err := hex.DecodeString(sum)
	return ok && err == nil && len(data) == 32 && strings.ToLower(sum) == sum
}
