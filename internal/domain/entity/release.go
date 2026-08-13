package entity

import "strings"

// Release represents a GitHub release with its downloadable assets.
type Release struct {
	TagName string
	Assets  []Asset
}

// Asset is a single file attached to a GitHub release.
type Asset struct {
	Name               string
	Size               int64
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

func isPrimaryBinaryAsset(name string) bool {
	// Most components use .zip for the primary binary asset:
	// rehlds-bin-*.zip, resemiclip-*.zip, rechecker-*.zip.
	// Debug builds are .7z and signatures are .asc.
	if strings.HasSuffix(name, ".zip") {
		return true
	}

	// Accept .tar.gz archives as primary binaries as well (AMX Mod X and others)
	if strings.HasSuffix(name, ".tar.gz") {
		return true
	}
	return false
}
