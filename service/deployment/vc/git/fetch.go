package git

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/viant/endly"
	"github.com/viant/endly/model/location"
	"github.com/viant/scy/cred"
	"github.com/viant/scy/cred/secret"
	git "gopkg.in/src-d/go-git.v4"
	"gopkg.in/src-d/go-git.v4/plumbing"
	"gopkg.in/src-d/go-git.v4/plumbing/format/packfile"
	"gopkg.in/src-d/go-git.v4/plumbing/protocol/packp"
	"gopkg.in/src-d/go-git.v4/plumbing/protocol/packp/capability"
	"gopkg.in/src-d/go-git.v4/plumbing/transport"
	githttp "gopkg.in/src-d/go-git.v4/plumbing/transport/http"
)

// FetchRequest resolves a branch, optionally populating an existing clone's object database.
type FetchRequest struct {
	Origin       *location.Resource `required:"true"`
	Branch       string             `required:"true"`
	Dest         *location.Resource
	RequireFiles map[string]string `description:"file paths and required regular expressions in the fetched tree"`
}

type FetchResponse struct {
	Branch   string
	Revision string
}

func (r *FetchRequest) Validate() error {
	if r.Origin == nil {
		return fmt.Errorf("missing git origin")
	}
	u, err := url.Parse(r.Origin.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.Path == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("git fetch requires an HTTPS repository URL without credentials, query or fragment")
	}
	if r.Dest != nil && (r.Dest.Scheme() != "file" || r.Dest.Path() == "") {
		return fmt.Errorf("git fetch destination must be a local clone")
	}
	if r.Dest == nil && len(r.RequireFiles) > 0 {
		return fmt.Errorf("git file validation requires a destination")
	}
	b := r.Branch
	if b == "HEAD" || strings.HasPrefix(b, "refs/") || strings.HasPrefix(b, "-") || strings.ContainsAny(b, " ~^:?*[\\") ||
		strings.Contains(b, "..") || strings.Contains(b, "@{") || strings.HasSuffix(b, ".") || strings.IndexFunc(b, unicode.IsControl) >= 0 {
		return fmt.Errorf("invalid git branch")
	}
	for _, part := range strings.Split(b, "/") {
		if part == "" || part[0] == '.' || strings.HasSuffix(part, ".lock") {
			return fmt.Errorf("invalid git branch")
		}
	}
	return nil
}

func (r *FetchRequest) auth(ctx *endly.Context) (transport.AuthMethod, error) {
	if r.Origin.Credentials == "" {
		return nil, nil
	}
	if ctx == nil || ctx.Secrets == nil {
		return nil, fmt.Errorf("git token secret lookup unavailable")
	}
	value, err := ctx.Secrets.Lookup(ctx.Background(), secret.Resource(r.Origin.Credentials))
	if err != nil || value == nil {
		return nil, fmt.Errorf("git token secret lookup failed")
	}
	// Scy decodes both key and basic targets into Generic for secret lookup.
	// Never use the serialized credential document as the Git password.
	var token string
	switch target := value.Target.(type) {
	case *cred.Generic:
		if target.Secret != "" && target.Password != "" {
			return nil, fmt.Errorf("ambiguous git credentials")
		}
		if target.Username != "" && target.Password != "" {
			return &githttp.BasicAuth{Username: target.Username, Password: target.Password}, nil
		}
		token = target.Secret
	case *cred.SecretKey:
		token = target.Secret
	case string:
		token = target
	}
	token = strings.TrimSpace(token)
	if token == "" || strings.IndexFunc(token, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		return nil, fmt.Errorf("empty or invalid git token secret")
	}
	return &githttp.BasicAuth{Username: "x-access-token", Password: token}, nil
}

func fetch(ctx *endly.Context, r *FetchRequest) (*FetchResponse, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	endpoint, err := transport.NewEndpoint(r.Origin.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid git endpoint")
	}
	var repo *git.Repository
	if r.Dest != nil {
		repo, err = git.PlainOpen(r.Dest.Path())
		if err != nil || !hasSource(repo, endpoint) {
			return nil, fmt.Errorf("git fetch requires a matching local clone for %s", endpoint.Path)
		}
	}
	auth, err := r.auth(ctx)
	if err != nil {
		return nil, err
	}
	// Use the explicit URL only. A clone may have different push URLs or stored credentials.
	client := githttp.NewClient(&http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }})
	session, err := client.NewUploadPackSession(endpoint, auth)
	if err != nil {
		return nil, fmt.Errorf("cannot open HTTPS git session")
	}
	defer session.Close()
	refs, err := session.AdvertisedReferences()
	if err != nil {
		return nil, fmt.Errorf("cannot list git refs for %s (check repository and credentials)", endpoint.Path)
	}
	hash := refs.References["refs/heads/"+r.Branch]
	if hash.IsZero() {
		return nil, fmt.Errorf("git branch %q not found in %s", r.Branch, endpoint.Path)
	}
	if repo != nil {
		if err := fetchCommit(ctx.Background(), repo, session, refs, r.Branch, hash); err != nil {
			return nil, err
		}
		if err := checkFiles(repo, hash, r.RequireFiles); err != nil {
			return nil, err
		}
	}
	return &FetchResponse{Branch: r.Branch, Revision: hash.String()}, nil
}

func checkFiles(repo *git.Repository, hash plumbing.Hash, required map[string]string) error {
	commit, err := repo.CommitObject(hash)
	if err != nil {
		return fmt.Errorf("missing fetched commit %s", hash)
	}
	for name, pattern := range required {
		expr, err := regexp.Compile(pattern)
		if err != nil {
			return fmt.Errorf("invalid expression for %s", name)
		}
		file, err := commit.File(name)
		if err != nil {
			return fmt.Errorf("missing %s at %s", name, hash)
		}
		content, err := file.Contents()
		if err != nil || !expr.MatchString(content) {
			return fmt.Errorf("required pattern did not match %s at %s", name, hash)
		}
	}
	return nil
}

func hasSource(repo *git.Repository, endpoint *transport.Endpoint) bool {
	remotes, err := repo.Remotes()
	if err != nil {
		return false
	}
	path := func(e *transport.Endpoint) string { return strings.TrimSuffix(strings.TrimPrefix(e.Path, "/"), ".git") }
	for _, remote := range remotes {
		for _, raw := range remote.Config().URLs {
			e, err := transport.NewEndpoint(raw)
			if err == nil && strings.EqualFold(e.Host, endpoint.Host) && path(e) == path(endpoint) {
				return true
			}
		}
	}
	return false
}

// Fetch the advertised commit in the same session. Only write objects, never refs,
// the index, FETCH_HEAD or the worktree. Request a self-contained pack without sideband.
func fetchCommit(ctx context.Context, repo *git.Repository, session transport.UploadPackSession, refs *packp.AdvRefs, branch string, hash plumbing.Hash) error {
	if _, err := repo.CommitObject(hash); err == nil {
		return nil
	}
	req := packp.NewUploadPackRequest()
	if refs.Capabilities.Supports(capability.OFSDelta) {
		if err := req.Capabilities.Set(capability.OFSDelta); err != nil {
			return err
		}
	}
	req.Wants = []plumbing.Hash{hash}
	for _, name := range []plumbing.ReferenceName{plumbing.HEAD, plumbing.ReferenceName("refs/heads/" + branch), plumbing.ReferenceName("refs/remotes/origin/" + branch)} {
		if ref, err := repo.Reference(name, true); err == nil {
			req.Haves = append(req.Haves, ref.Hash())
		}
	}
	response, err := session.UploadPack(ctx, req)
	if err != nil {
		return fmt.Errorf("git fetch failed for %s", hash)
	}
	defer response.Close()
	if err := packfile.UpdateObjectStorage(repo.Storer, response); err != nil {
		return fmt.Errorf("failed to store git pack for %s", hash)
	}
	return nil
}
