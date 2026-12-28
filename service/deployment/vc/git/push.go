package git

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/viant/endly"
	git "gopkg.in/src-d/go-git.v4"
	"gopkg.in/src-d/go-git.v4/config"
	"gopkg.in/src-d/go-git.v4/plumbing"
)

func push(ctx *endly.Context, r *PushRequest) (*PushResponse, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	repo, err := git.PlainOpen(r.Source.Path())
	if err != nil {
		return nil, err
	}
	plan, err := preparePush(ctx, repo, r)
	if err != nil {
		return nil, err
	}
	return plan.run(ctx, repo)
}

type pushPlan struct {
	remote  *git.Remote
	branch  plumbing.ReferenceName
	options git.PushOptions
}

func preparePush(ctx *endly.Context, repo *git.Repository, r *PushRequest) (*pushPlan, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	head, err := repo.Reference(plumbing.HEAD, false)
	if err != nil || !head.Target().IsBranch() {
		return nil, fmt.Errorf("git push requires a checked-out branch")
	}
	branch := head.Target()
	if err := validateBranch(branch.Short()); err != nil {
		return nil, err
	}
	if r.Branch != "" && r.Branch != branch.Short() {
		return nil, fmt.Errorf("expected branch %q, checked out %q", r.Branch, branch.Short())
	}

	cfg, err := repo.Config()
	if err != nil {
		return nil, fmt.Errorf("cannot read local git configuration")
	}
	remote := cfg.Remotes["origin"]
	if remote == nil || len(remote.URLs) != 1 || len(cfg.Raw.Section("remote").Subsection("origin").Options.GetAll("pushurl")) > 0 {
		return nil, fmt.Errorf("git push requires one origin URL and no separate pushurl")
	}
	raw := remote.URLs[0]
	credentials := r.Credentials
	if r.Origin != nil {
		if r.Origin.URL != raw {
			return nil, fmt.Errorf("git push origin mismatch")
		}
		if r.Origin.Credentials != "" {
			credentials = r.Origin.Credentials
		}
	}
	if publicOrigin(raw) != raw {
		return nil, fmt.Errorf("git push requires a clean origin URL without embedded credentials or query")
	}
	auth, err := getAuth(ctx, raw, credentials)
	if err != nil {
		return nil, err
	}
	// go-git's default push refspec includes all branches.
	spec := config.RefSpec(branch.String() + ":" + branch.String())
	return &pushPlan{remote: git.NewRemote(repo.Storer, remote), branch: branch, options: git.PushOptions{RemoteName: "origin", RefSpecs: []config.RefSpec{spec}, Auth: auth}}, nil
}

func (p *pushPlan) run(ctx *endly.Context, repo *git.Repository) (*PushResponse, error) {
	head, err := repo.Head()
	if err != nil || head.Name() != p.branch {
		return nil, fmt.Errorf("git branch changed before push")
	}
	err = p.remote.PushContext(ctx.Background(), &p.options)
	if err != nil && err != git.NoErrAlreadyUpToDate {
		return nil, fmt.Errorf("cannot push %s to origin (check access and fast-forward history)", p.branch.Short())
	}
	return &PushResponse{Branch: p.branch.Short(), Revision: head.Hash().String(), AlreadyUpToDate: err == git.NoErrAlreadyUpToDate}, nil
}

// Omit embedded HTTPS credentials and query parameters from workflow events.
func publicOrigin(raw string) string {
	if !strings.Contains(raw, "://") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.Scheme != "ssh" {
		u.User = nil
	} else if u.User != nil {
		u.User = url.User(u.User.Username())
	}
	u.RawQuery = ""
	u.Fragment = ""
	u.ForceQuery = false
	return u.String()
}
