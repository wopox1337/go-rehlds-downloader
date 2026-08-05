package entity

// Component describes a downloadable ReHLDS ecosystem package.
type Component struct {
	ID           string
	Name         string
	GitHubRepo   string
	DownloadPath string
}
