package entity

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

// PrimaryAsset returns the main binary archive (*.zip) for server deployment.
func (r Release) PrimaryAsset() (Asset, bool) {
	for _, a := range r.Assets {
		if isPrimaryBinaryAsset(a.Name) {
			return a, true
		}
	}
	return Asset{}, false
}

func isPrimaryBinaryAsset(name string) bool {
	// Naming varies per component (rehlds-bin-*.zip, resemiclip-*.zip,
	// rechecker_*.zip), so the .zip extension is the only reliable marker:
	// debug builds are .7z and signatures are .asc.
	return len(name) > 4 && name[len(name)-4:] == ".zip"
}
