package source

import (
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	githubclient "github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/github"
)

// classifyURL maps a source URL to a source kind for sources that do not
// declare one explicitly. This is a transitional fallback for backwards
// compatibility with catalogs that predate the `kind` field: long-term
// dispatch is kind-driven (see Resolver). URL inspection stays isolated here,
// in infrastructure.
func classifyURL(rawURL string) entity.SourceKind {
	if githubclient.IsGitHubURL(rawURL) {
		return githubclient.Kind
	}
	return DirectKind
}
