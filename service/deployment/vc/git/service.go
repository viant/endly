package git

import (
	"fmt"
	"strings"
	"time"

	"github.com/viant/endly"
	"github.com/viant/endly/model/msg"
	"gopkg.in/src-d/go-git.v4"
	"gopkg.in/src-d/go-git.v4/plumbing/object"
)

const ServiceID = "vc/git"

type service struct {
	*endly.AbstractService
}

func (s *service) clone(context *endly.Context, request *CheckoutRequest) (*git.Repository, error) {
	options := &git.CloneOptions{
		URL:   request.Origin.URL,
		Depth: request.Depth,
	}
	var err error
	if request.Origin.Credentials != "" {
		if options.Auth, err = getAuth(context, request.Origin.URL, request.Origin.Credentials); err != nil {
			return nil, err
		}
	}
	return git.PlainCloneContext(context.Background(), request.Dest.Path(), false, options)
}

func (s *service) checkout(context *endly.Context, request *CheckoutRequest) (*CheckoutResponse, error) {
	destFile := request.Dest.Path()
	repository, err := git.PlainOpen(destFile)
	if err == git.ErrRepositoryNotExists {
		if _, err = s.clone(context, request); err != nil {
			return nil, err
		}
		result, err := s.status(context, &StatusRequest{Source: request.Dest})
		if err != nil {
			return nil, err
		}
		return &CheckoutResponse{Info: result.Info}, nil
	}
	if err != nil {
		return nil, err
	}
	if !matchesOrigin(repository, request.Origin) {
		return nil, fmt.Errorf("git checkout origin mismatch")
	}

	worktree, err := repository.Worktree()
	if err != nil {
		return nil, fmt.Errorf("failed to get worktree, %v", err)
	}

	pullOptions := &git.PullOptions{RemoteName: "origin"}
	if head, headErr := repository.Head(); headErr == nil && head.Name().IsBranch() {
		pullOptions.ReferenceName = head.Name()
	}
	if request.Origin.Credentials != "" {
		if pullOptions.Auth, err = getAuth(context, request.Origin.URL, request.Origin.Credentials); err != nil {
			return nil, err
		}
	}
	if err = worktree.PullContext(context.Background(), pullOptions); err != nil {
		if err != git.NoErrAlreadyUpToDate {
			return nil, err
		}
	}
	statusResponse, err := s.status(context, &StatusRequest{Source: request.Dest})
	if err != nil {
		return nil, err
	}
	response := CheckoutResponse(*statusResponse)
	return &response, err
}

func (s *service) status(context *endly.Context, request *StatusRequest) (*StatusResponse, error) {
	response := &StatusResponse{NewInfo()}
	destLocation := request.Source.Path()
	repository, err := git.PlainOpen(destLocation)
	if err != nil {
		response.IsVersionControlManaged = false
		return response, nil
	}
	worktree, err := repository.Worktree()
	if err != nil {
		return nil, fmt.Errorf("failed to get worktree, %v", err)
	}
	status, err := worktree.Status()
	if err != nil {
		return nil, fmt.Errorf("failed to get status, %v", err)
	}

	config, err := repository.Config()
	if err != nil {
		return nil, err
	}
	if origin, has := config.Remotes["origin"]; has {
		if len(origin.URLs) > 0 {
			response.Origin = publicOrigin(origin.URLs[0])
		}
	}
	if head, err := repository.Head(); err == nil {
		response.Revision = head.Hash().String()
		if head.Name().IsBranch() {
			response.Branch = head.Name().Short()
		}
	}
	response.IsUptoDate = status.IsClean()
	for k, v := range status {
		switch v.Staging {
		case git.Untracked:
			response.Untracked = append(response.Untracked, k)
		case git.Added:
			response.Added = append(response.Added, k)
		case git.Modified, git.Renamed:
			response.Modified = append(response.Modified, k)
		case git.Deleted:
			response.Deleted = append(response.Deleted, k)
		}
	}
	return response, nil
}

func (s *service) registerRoutes() {

	s.Register(&endly.Route{
		Action: "fetch",
		RequestInfo: &endly.ActionInfo{
			Description: "resolve an HTTPS branch and optionally fetch its objects without checkout",
		},
		RequestProvider:  func() interface{} { return &FetchRequest{} },
		ResponseProvider: func() interface{} { return &FetchResponse{} },
		Handler: func(ctx *endly.Context, request interface{}) (interface{}, error) {
			return fetch(ctx, request.(*FetchRequest))
		},
	})

	s.Register(&endly.Route{
		Action: "checkout",
		RequestInfo: &endly.ActionInfo{
			Description: "checkout checkout origin into dest",
		},
		RequestProvider: func() interface{} {
			return &CheckoutRequest{}
		},
		ResponseProvider: func() interface{} {
			return &CheckoutResponse{}
		},
		Handler: func(context *endly.Context, request interface{}) (interface{}, error) {
			if req, ok := request.(*CheckoutRequest); ok {
				return s.checkout(context, req)
			}
			return nil, fmt.Errorf("unsupported request type: %T", request)
		},
	})

	s.Register(&endly.Route{
		Action: "status",
		RequestInfo: &endly.ActionInfo{
			Description: "status get repo status",
		},
		RequestProvider: func() interface{} {
			return &StatusRequest{}
		},
		ResponseProvider: func() interface{} {
			return &StatusResponse{}
		},
		Handler: func(context *endly.Context, request interface{}) (interface{}, error) {
			if req, ok := request.(*StatusRequest); ok {
				response, err := s.status(context, req)
				if err == nil {
					context.Publish(&OutputEvent{msg.NewOutputEvent("", "git", response)})

				}
				return response, err

			}
			return nil, fmt.Errorf("unsupported request type: %T", request)
		},
	})

	s.Register(&endly.Route{
		Action:           "push",
		RequestInfo:      &endly.ActionInfo{Description: "push only the current branch to origin without force"},
		RequestProvider:  func() interface{} { return &PushRequest{} },
		ResponseProvider: func() interface{} { return &PushResponse{} },
		Handler: func(ctx *endly.Context, request interface{}) (interface{}, error) {
			return push(ctx, request.(*PushRequest))
		},
	})

	s.Register(&endly.Route{
		Action: "commit",
		RequestInfo: &endly.ActionInfo{
			Description: "commit tracked changes and push the current branch unless localOnly is set",
		},
		RequestProvider: func() interface{} {
			return &CommitRequest{}
		},
		ResponseProvider: func() interface{} {
			return &CommitResponse{}
		},
		Handler: func(context *endly.Context, request interface{}) (interface{}, error) {
			if req, ok := request.(*CommitRequest); ok {
				response, err := s.commit(context, req)
				if err == nil {
					context.Publish(&OutputEvent{msg.NewOutputEvent("", "git", response)})

				}
				return response, err

			}
			return nil, fmt.Errorf("unsupported request type: %T", request)
		},
	})

}

func (s *service) author(context *endly.Context, credentials string) *object.Signature {
	author := &object.Signature{
		Name:  "Endly",
		Email: "endly@gmail.com",
		When:  time.Now(),
	}
	if credentials == "" {
		return author
	}
	credConfig, err := context.Secrets.GetCredentials(context.Background(), credentials)
	if err != nil {
		return author
	}
	if credConfig.Username != "" {
		if index := strings.Index(credConfig.Username, "@"); index != -1 {
			author.Email = credConfig.Username
			author.Name = string(credConfig.Username[:index])
		} else {
			author.Name = credConfig.Username
		}
	}
	if credConfig.Email != "" {
		author.Email = credConfig.Email
	}
	return author
}

func (s *service) commit(context *endly.Context, request *CommitRequest) (*CommitResponse, error) {
	destLocation := request.Source.Path()
	repository, err := git.PlainOpen(destLocation)
	if err != nil {
		return nil, err
	}
	workTree, err := repository.Worktree()
	if err != nil {
		return nil, err
	}
	var plan *pushPlan
	if !request.LocalOnly {
		plan, err = preparePush(context, repository, &PushRequest{Source: request.Source, Origin: request.Origin, Credentials: request.Credentials, Branch: request.Branch})
		if err != nil {
			return nil, err
		}
	}
	author := &object.Signature{Name: request.AuthorName, Email: request.AuthorEmail, When: time.Now()}
	if request.AuthorName == "" {
		credentials := request.Credentials
		if request.Origin != nil && request.Origin.Credentials != "" {
			credentials = request.Origin.Credentials
		}
		if request.LocalOnly {
			credentials = ""
		}
		author = s.author(context, credentials)
	}
	status, err := workTree.Status()
	if err != nil {
		return nil, err
	}
	if !hasChanges(status, request.StagedOnly) {
		return nil, fmt.Errorf("no changes to commit")
	}
	hash, err := workTree.Commit(request.Message, &git.CommitOptions{All: !request.StagedOnly, Author: author})
	if err != nil {
		return nil, err
	}
	if plan != nil {
		if _, err = plan.run(context, repository); err != nil {
			return nil, fmt.Errorf("created local commit %s, push failed: %w", hash, err)
		}
	}
	statusResponse, err := s.status(context, &StatusRequest{Source: request.Source})
	if err != nil {
		return nil, err
	}
	return &CommitResponse{Info: statusResponse.Info}, nil
}

func New() endly.Service {
	var result = &service{
		AbstractService: endly.NewAbstractService(ServiceID),
	}
	result.AbstractService.Service = result
	result.registerRoutes()
	return result
}

func hasChanges(status git.Status, stagedOnly bool) bool {
	for _, entry := range status {
		if entry.Staging != git.Unmodified && entry.Staging != git.Untracked {
			return true
		}
		if !stagedOnly && (entry.Worktree == git.Modified || entry.Worktree == git.Deleted) {
			return true
		}
	}
	return false
}
