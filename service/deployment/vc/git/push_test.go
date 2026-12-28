package git

import (
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/viant/endly"
	"github.com/viant/endly/model/location"
	"github.com/viant/endly/service/credential"
	"github.com/viant/scy"
	"github.com/viant/scy/cred"
	git "gopkg.in/src-d/go-git.v4"
	"gopkg.in/src-d/go-git.v4/config"
	"gopkg.in/src-d/go-git.v4/plumbing"
	githttp "gopkg.in/src-d/go-git.v4/plumbing/transport/http"
)

// Run the Git HTTP backend only against an isolated repository on loopback.
func TestScyCommitPushAndCheckout(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is required for the local HTTP backend")
	}
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_COMMON_DIR"} {
		t.Setenv(k, "")
	}
	bare := filepath.Join(root, "project.git")
	_, err = git.PlainInit(bare, true)
	if err != nil {
		t.Fatal(err)
	}
	const token = "test-only-git-token"
	backend := &cgi.Handler{Path: gitPath, Args: []string{"http-backend"}, Dir: root, Env: []string{
		"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=fixture", "GIT_CONFIG_NOSYSTEM=1", "HOME=" + root,
	}}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if !ok || user != "x-access-token" || password != token {
			http.Error(w, "invalid test credentials", 401)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	defer server.Close()
	original := secureHTTP
	secureHTTP = githttp.NewClient(server.Client())
	defer func() { secureHTTP = original }()

	ctx := &endly.Context{Secrets: credential.NewService()}
	const key = "blowfish://env/TEST_GIT_KEY"
	t.Setenv("TEST_GIT_KEY", "test-only-encryption-key")
	file := filepath.Join(root, "key.json")
	target := &cred.SecretKey{Key: "GITHUB_TOKEN", Secret: token}
	if err := scy.New().Store(t.Context(), scy.NewSecret(target, scy.NewResource(target, file, key))); err != nil {
		t.Fatal(err)
	}
	resource := file + "|" + key
	origin := location.NewResource(server.URL+"/project.git", location.WithCredentials(resource))
	dir := filepath.Join(root, "local")
	source := location.NewResource(dir)
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{origin.URL}}); err != nil {
		t.Fatal(err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "value"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("first")
	if _, err := wt.Add("value"); err != nil {
		t.Fatal(err)
	}
	svc := New().(*service)
	commit := &CommitRequest{Source: source, Message: "local first", StagedOnly: true, LocalOnly: true, AuthorName: "Test", AuthorEmail: "test@example.org"}
	local, err := svc.commit(ctx, commit)
	if err != nil {
		t.Fatal(err)
	}
	readRemote := func() *git.Repository {
		t.Helper()
		remote, err := git.PlainOpen(bare)
		if err != nil {
			t.Fatal(err)
		}
		return remote
	}
	if _, err = readRemote().Head(); err == nil {
		t.Fatal("local commit contacted remote")
	}
	if err := repo.Storer.SetReference(plumbing.NewHashReference("refs/heads/unrelated", plumbing.NewHash(local.Revision))); err != nil {
		t.Fatal(err)
	}
	req := &PushRequest{Origin: origin, Source: source, Branch: "other"}
	if _, err := push(ctx, req); err == nil {
		t.Fatal("branch guard ignored")
	}
	req.Branch = local.Branch
	pushed, err := push(ctx, req)
	if err != nil || pushed.Revision != local.Revision || pushed.AlreadyUpToDate {
		t.Fatalf("initial push: %v %v", pushed, err)
	}
	if _, err := readRemote().Reference("refs/heads/unrelated", false); err == nil {
		t.Fatal("pushed unrelated branch")
	}
	if again, err := push(ctx, req); err != nil || !again.AlreadyUpToDate {
		t.Fatalf("repeat push: %v %v", again, err)
	}

	copyPath := filepath.Join(root, "copy")
	checkout := &CheckoutRequest{Origin: origin, Dest: location.NewResource(copyPath)}
	if _, err = svc.checkout(ctx, checkout); err != nil {
		t.Fatal(err)
	}
	write("second")
	if _, err = svc.commit(ctx, commit); err == nil {
		t.Fatal("staged-only included worktree changes")
	}
	commit.Message = "second"
	commit.LocalOnly = false
	commit.StagedOnly = false
	commit.Credentials = resource
	if _, err = svc.commit(ctx, commit); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.checkout(ctx, checkout); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(copyPath, "value")); err != nil || string(data) != "second" {
		t.Fatal("pull did not update the second checkout")
	}
	data, err := os.ReadFile(filepath.Join(copyPath, ".git", "config"))
	if err != nil || strings.Contains(string(data), token) || strings.Contains(string(data), resource) {
		t.Fatal("credential persisted in clone")
	}

	// Diverge the two copies and verify that push cannot overwrite the remote.
	write("origin advances")
	latest, err := svc.commit(ctx, commit)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(copyPath, "value"), []byte("local diverges"), 0600); err != nil {
		t.Fatal(err)
	}
	commit.Source = checkout.Dest
	commit.LocalOnly = true
	if _, err = svc.commit(ctx, commit); err != nil {
		t.Fatal(err)
	}
	req.Source = checkout.Dest
	if _, err = push(ctx, req); err == nil {
		t.Fatal("accepted non-fast-forward push")
	}
	head, err := readRemote().Head()
	if err != nil || head.Hash().String() != latest.Revision {
		t.Fatal("divergent push changed the remote")
	}
}

func TestOriginGuards(t *testing.T) {
	if got := publicOrigin("https://name:token@example.org/r.git?auth=token"); got != "https://example.org/r.git" {
		t.Fatal("origin credential was exposed")
	}
	if _, err := getAuth(nil, "http://example.org/r.git", "key"); err == nil {
		t.Fatal("accepted plaintext token transport")
	}
}
