package git

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/viant/endly"
	"github.com/viant/endly/model/location"
	"github.com/viant/endly/service/credential"
	"github.com/viant/scy"
	"github.com/viant/scy/cred"
	_ "github.com/viant/scy/kms/blowfish"
	git "gopkg.in/src-d/go-git.v4"
	"gopkg.in/src-d/go-git.v4/plumbing/object"
	"gopkg.in/src-d/go-git.v4/plumbing/transport"
	githttp "gopkg.in/src-d/go-git.v4/plumbing/transport/http"
	"gopkg.in/src-d/go-git.v4/plumbing/transport/server"
)

func TestFetchObjectsWithoutCheckout(t *testing.T) {
	dir := t.TempDir()
	remote, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := remote.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "version"), []byte("v1"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = tree.Add("version"); err != nil {
		t.Fatal(err)
	}
	hash, err := tree.Commit("release", &git.CommitOptions{Author: &object.Signature{Name: "Test", Email: "test@example.org"}})
	if err != nil {
		t.Fatal(err)
	}
	ep, err := transport.NewEndpoint("https://example.org/project.git")
	if err != nil {
		t.Fatal(err)
	}
	client := server.NewClient(server.MapLoader{ep.String(): remote.Storer})
	session, err := client.NewUploadPackSession(ep, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	refs, err := session.AdvertisedReferences()
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	local, err := git.PlainInit(dest, false)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dest, "version")
	if err = os.WriteFile(path, []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = fetchCommit(t.Context(), local, session, refs, "master", hash); err != nil {
		t.Fatal(err)
	}
	if err = checkFiles(local, hash, map[string]string{"version": "^v1$"}); err != nil {
		t.Fatal(err)
	}
	if err = checkFiles(local, hash, map[string]string{"version": "^v2$"}); err == nil {
		t.Fatal("accepted incompatible version")
	}
	if _, err = local.Head(); err == nil {
		t.Fatal("fetch moved HEAD")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "local" {
		t.Fatal("fetch changed working file")
	}
}

func TestFetchSecrets(t *testing.T) {
	const token = "git-test-only"
	const key = "blowfish://env/TEST_GIT_SECRET_KEY"
	t.Setenv("TEST_GIT_SECRET_KEY", "test-key-for-fixtures")
	dir := t.TempDir()
	ctx := &endly.Context{Secrets: credential.NewService()}
	for name, target := range map[string]any{
		"key":   &cred.SecretKey{Key: "GITHUB_TOKEN", Secret: token},
		"basic": &cred.Basic{Username: "git-user", Password: token},
		"plain": nil,
	} {
		t.Run(name, func(t *testing.T) {
			resource := filepath.Join(dir, name)
			if target == nil {
				if err := os.WriteFile(resource, []byte(token+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				resource += ".json"
				s := scy.NewSecret(target, scy.NewResource(target, resource, key))
				if err := scy.New().Store(ctx.Background(), s); err != nil {
					t.Fatal(err)
				}
				resource += "|" + key
			}
			req := &FetchRequest{Origin: location.NewResource("https://example.org/project.git", location.WithCredentials(resource)), Branch: "release/test"}
			if err := req.Validate(); err != nil {
				t.Fatal(err)
			}
			method, err := httpsAuth(ctx, req.Origin.Credentials)
			if err != nil {
				t.Fatal(err)
			}
			auth, ok := method.(*githttp.BasicAuth)
			expected := "x-access-token"
			if name == "basic" {
				expected = "git-user"
			}
			if !ok || auth.Password != token || auth.Username != expected {
				t.Fatal("incorrect git authorization")
			}
			body, err := json.Marshal(req)
			if err != nil || strings.Contains(string(body), token) {
				t.Fatal("unexpected credential in workflow request")
			}
		})
	}
}

func TestFetchRejectsUnsafeInput(t *testing.T) {
	ctx := &endly.Context{Secrets: credential.NewService()}
	for _, raw := range []string{"http://example.org/a.git", "https://user:password@example.org/a.git", "https://example.org/a.git?t=secret"} {
		req := &FetchRequest{Origin: &location.Resource{URL: raw}, Branch: "main"}
		if err := req.Validate(); err == nil {
			t.Fatal("accepted unsafe URL")
		}
	}
	origin := location.NewResource("https://example.org/project.git")
	for _, branch := range []string{"", "HEAD", "refs/heads/main", "../main", "main:other", "heads/*", "main.lock"} {
		if err := (&FetchRequest{Origin: origin, Branch: branch}).Validate(); err == nil {
			t.Errorf("accepted %q", branch)
		}
	}
	for _, invalid := range []string{"", "token\nsecond", `{"Key":"GITHUB_TOKEN","EncryptedSecret":"unavailable"}`} {
		path := filepath.Join(t.TempDir(), "token")
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		origin.Credentials = path
		if _, err := httpsAuth(ctx, origin.Credentials); err == nil {
			t.Fatal("accepted missing or invalid token")
		}
	}
}
