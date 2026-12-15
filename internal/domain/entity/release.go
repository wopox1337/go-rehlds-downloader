package entity

import (
	"path"
	"strings"
)

// Release represents a GitHub release with its downloadable assets.
type Release struct {
	TagName string
	Assets  []Asset
}

// Asset is a single file attached to a GitHub release.
type Asset struct {
	Name               string
	Size               int64
	Digest             string // Expected digest, using the algorithm:hex format.
	BrowserDownloadURL string
}

// PrimaryAsset returns the main binary archive for server deployment.
func (r Release) PrimaryAsset() (Asset, bool) {
	for _, a := range r.Assets {
		if isPrimaryBinaryAsset(a.Name) {
			return a, true
		}
	}
	return Asset{}, false
}

// SelectAsset returns the asset matching the given glob pattern. An empty
// pattern (no asset_pattern configured for the source) falls back to
// PrimaryAsset.
func (r Release) SelectAsset(pattern string) (Asset, bool) {
	if pattern == "" {
		return r.PrimaryAsset()
	}
	for _, a := range r.Assets {
		ok, err := path.Match(pattern, a.Name)
		if err == nil && ok {
			return a, true
		}
	}
	return Asset{}, false
}

func isPrimaryBinaryAsset(name string) bool {
	// Most components use .zip for the primary binary asset:
	// rehlds-bin-*.zip, resemiclip-*.zip, rechecker-*.zip.
	// Debug builds are .7z and signatures are .asc.
	if strings.HasSuffix(name, ".zip") {
		return true
	}

	// Accept compressed tar archives as primary binaries as well.
	if strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tar.xz") {
		return true
	}
	return false
}
