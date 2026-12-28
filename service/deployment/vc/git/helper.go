package git

import (
	"github.com/viant/endly/model/location"
	"gopkg.in/src-d/go-git.v4"
)

func matchesOrigin(repository *git.Repository, resource *location.Resource) bool {
	// Pull uses the first URL of origin, never a matching secondary remote.
	remote, err := repository.Remote("origin")
	if err != nil || len(remote.Config().URLs) == 0 {
		return false
	}
	return remote.Config().URLs[0] == resource.URL
}
