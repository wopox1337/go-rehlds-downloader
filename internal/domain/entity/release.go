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

// PrimaryAsset returns the main binary archive (-bin-*.zip) for server deployment.
func (r Release) PrimaryAsset() (Asset, bool) {
	for _, a := range r.Assets {
		if isPrimaryBinaryAsset(a.Name) {
			return a, true
		}
	}
	return Asset{}, false
}

func isPrimaryBinaryAsset(name string) bool {
	// ReHLDS ecosystem publishes server binaries as *-bin-*.zip archives.
	if len(name) < 8 {
		return false
	}
	hasBin := false
	for i := 0; i <= len(name)-5; i++ {
		if name[i:i+5] == "-bin-" {
			hasBin = true
			break
		}
	}
	return hasBin && len(name) > 4 && name[len(name)-4:] == ".zip"
}
