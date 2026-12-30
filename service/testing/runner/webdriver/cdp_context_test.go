package webdriver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	selog "github.com/tebeka/selenium/log"
	"github.com/viant/endly"
	"github.com/viant/endly/service/workflow"
)

func TestIsolatedSessionOptions(t *testing.T) {
	for _, req := range []*OpenSessionRequest{
		{IsolatedContext: true},
		{IsolatedContext: true, DirectCDP: true, DebuggerAddress: "localhost:9000"},
		{IsolatedContext: true, DirectCDP: true, DebuggerAddress: "localhost:9000", SessionID: "a", DownloadDir: "../shared"},
		{DownloadDir: "unscoped"},
	} {
		require.Error(t, req.Init())
	}
	_, err := connectCDP(t.Context(), "example.org:9000", true, "")
	require.ErrorContains(t, err, "loopback")
	fake := newFakeCDPServer(t)
	_, err = connectCDP(t.Context(), fake.server.URL, true, "")
	require.Error(t, err, "must not fall back to the first page")
}

// Set ENDLY_TEST_CHROME to a Chrome executable. Never attach to a user's profile.
func startIsolatedTestChrome(t *testing.T) string {
	t.Helper()
	binary := os.Getenv("ENDLY_TEST_CHROME")
	if binary == "" {
		t.Skip("set ENDLY_TEST_CHROME to run the headless integration test")
	}
	profile := t.TempDir()
	cmd := exec.Command(binary, "--headless=new", "--no-first-run", "--no-default-browser-check", "--disable-background-networking", "--user-data-dir="+profile, "--remote-debugging-port=0", "about:blank")
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Signal(os.Interrupt); _ = cmd.Wait() })
	var address string
	require.Eventually(t, func() bool {
		data, err := os.ReadFile(filepath.Join(profile, "DevToolsActivePort"))
		if err != nil || !strings.Contains(string(data), "\n") {
			return false
		}
		address = "127.0.0.1:" + strings.Split(string(data), "\n")[0]
		return true
	}, 15*time.Second, 25*time.Millisecond)
	return address
}

func TestIsolatedSessionsLive(t *testing.T) {
	address := startIsolatedTestChrome(t)
	var arrivals atomic.Int32
	both := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/job-") {
			if arrivals.Add(1) == 2 {
				close(both)
			}
			select {
			case <-both:
			case <-time.After(5 * time.Second):
				http.Error(w, "workflows did not overlap", http.StatusRequestTimeout)
				return
			}
		}
		if r.URL.Path == "/download" {
			w.Header().Set("Content-Disposition", "attachment; filename=sample.txt")
			cookie, err := r.Cookie("account")
			if err == nil {
				fmt.Fprint(w, cookie.Value)
			}
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "alpha" || name == "beta" {
			http.SetCookie(w, &http.Cookie{Name: "account", Value: name, Path: "/"})
		}
		fmt.Fprintf(w, "<title>%s</title>", name)
	}))
	defer server.Close()
	ctx := endly.New().NewContext(nil)
	defer ctx.Close()
	svc := New().(*service)
	open := func(id, dir string) *directCDPDriver {
		t.Helper()
		req := &OpenSessionRequest{SessionID: id, DebuggerAddress: address, DirectCDP: true, IsolatedContext: true, DownloadDir: dir}
		require.NoError(t, req.Init())
		response, err := svc.open(ctx, req)
		require.NoError(t, err)
		require.NotEmpty(t, response.BrowserContextID)
		_, err = svc.open(ctx, req)
		require.Error(t, err)
		session, ok := lookupSession(ctx, id)
		require.True(t, ok)
		return session.driver.(*directCDPDriver)
	}
	dirA, dirB := t.TempDir(), t.TempDir()
	a, b := open("a", dirA), open("b", dirB)
	require.NotEqual(t, a.isolated.id, b.isolated.id)
	require.NotEqual(t, a.SessionID(), b.SessionID())
	require.Error(t, b.SwitchWindow(a.SessionID()))
	_, err := a.CDPCommand("Target.getTargets", nil)
	require.Error(t, err)
	storage := map[string]any{"securityOrigin": server.URL, "isLocalStorage": true}
	navigate := func(driver *directCDPDriver, name string) error {
		if err := driver.Get(server.URL + "/" + name); err != nil {
			return err
		}
		_, err := driver.CDPCommand("DOMStorage.setDOMStorageItem", map[string]any{"storageId": storage, "key": "identity", "value": name})
		return err
	}
	results := make(chan error, 2)
	go func() { results <- navigate(a, "alpha") }()
	go func() { results <- navigate(b, "beta") }()
	err1, err2 := <-results, <-results
	require.NoError(t, err1)
	require.NoError(t, err2)
	t.Run("scoped performance", func(t *testing.T) {
		before, err := svc.performance(ctx, &PerformanceRequest{SessionID: "a"})
		require.NoError(t, err)
		_, err = a.ExecuteScript(`performance.measure("test.load", {start:performance.now(), detail:{kind:"read", extra:"private"}});
			return fetch("/resource?omit=private").then(r => r.text())`, nil)
		require.NoError(t, err)
		req := &PerformanceRequest{SessionID: "a", NamePrefix: "test.", DetailFields: []string{"kind"},
			IncludeResources: true, TimeOrigin: before.TimeOrigin, SinceMs: before.NowMs,
			MinMatches: 1, MatchDetail: map[string]string{"kind": "read"}, TimeoutMs: 500}
		var after *PerformanceResponse
		require.Eventually(t, func() bool {
			after, err = svc.performance(ctx, req)
			return err == nil && len(after.Resources) > 0
		}, 2*time.Second, 10*time.Millisecond)
		require.Len(t, after.Measures, 1)
		require.Equal(t, "read", after.Measures[0]["detail"].(map[string]interface{})["kind"])
		evidence, err := json.Marshal(after)
		require.NoError(t, err)
		require.Contains(t, string(evidence), "/resource")
		require.NotContains(t, string(evidence), "private")
		other, err := svc.performance(ctx, &PerformanceRequest{SessionID: "b", NamePrefix: "test."})
		require.NoError(t, err)
		require.Empty(t, other.Measures)
		_, err = svc.performance(ctx, &PerformanceRequest{SessionID: "b", NamePrefix: "test.", MinMatches: 1})
		require.ErrorContains(t, err, "expected at least")
		req.TimeOrigin++
		_, err = svc.performance(ctx, req)
		require.ErrorContains(t, err, "origin changed")
	})
	check := func(driver *directCDPDriver, name, other, dir string) {
		t.Helper()
		cookie, err := driver.GetCookie("account")
		require.NoError(t, err)
		require.Equal(t, name, cookie.Value)
		raw, err := driver.CDPCommand("DOMStorage.getDOMStorageItems", map[string]any{"storageId": storage})
		require.NoError(t, err)
		require.JSONEq(t, fmt.Sprintf(`{"entries":[["identity","%s"]]}`, name), string(raw))
		logs, err := driver.Log(selog.Performance)
		require.NoError(t, err)
		evidence, err := json.Marshal(logs)
		require.NoError(t, err)
		require.Contains(t, string(evidence), server.URL+"/"+name)
		require.NotContains(t, string(evidence), server.URL+"/"+other)
		_, err = driver.CDPCommand("Page.navigate", map[string]any{"url": server.URL + "/download"})
		require.NoError(t, err)
		require.Eventually(t, func() bool {
			data, err := os.ReadFile(filepath.Join(dir, "sample.txt"))
			return err == nil && string(data) == name
		}, 5*time.Second, 25*time.Millisecond)
	}
	check(a, "alpha", "beta", dirA)
	check(b, "beta", "alpha", dirB)
	first := a.SessionID()
	tab, err := a.OpenTab("about:blank")
	require.NoError(t, err)
	require.Error(t, b.SwitchWindow(tab))
	handles, err := b.WindowHandles()
	require.NoError(t, err)
	require.Equal(t, []string{b.SessionID()}, handles)
	require.NoError(t, a.Close())
	require.Equal(t, first, a.SessionID())
	require.NoError(t, a.Close())
	handles, err = a.WindowHandles()
	require.NoError(t, err)
	require.Empty(t, handles)
	_, err = svc.close(ctx, &CloseSessionRequest{SessionID: "a"})
	require.NoError(t, err)
	cookie, err := b.GetCookie("account")
	require.NoError(t, err)
	require.Equal(t, "beta", cookie.Value)
	fresh := open("a", dirA)
	require.NotEqual(t, a.isolated.id, fresh.isolated.id)
	require.NoError(t, fresh.Get(server.URL+"/fresh"))
	cookies, err := fresh.GetCookies()
	require.NoError(t, err)
	require.Empty(t, cookies)

	owned, cancel := context.WithCancel(t.Context())
	disposable, err := connectCDP(owned, address, true, "")
	require.NoError(t, err)
	cancel()
	select {
	case <-disposable.isolated.browser.closed:
	case <-time.After(6 * time.Second):
		t.Fatal("cancelled context leaked")
	}
	require.NoError(t, disposable.Quit())
	require.NoError(t, disposable.Quit())

	// Exercise the actual inline workflow parser, async join and WebDriver routes.
	root := t.TempDir()
	parent := "pipeline:\n  jobs:\n    multiAction: true\n    asyncLimit: 2\n"
	for _, name := range []string{"alpha", "beta"} {
		child := filepath.Join(root, name+".yaml")
		body := fmt.Sprintf(`pipeline:
  open:
    action: webdriver:open
    sessionID: %s
    directCDP: true
    debuggerAddress: %s
    isolatedContext: true
  navigate:
    action: webdriver:run
    sessionID: %s
    commands:
      - page.goto("%s/job-%s")
      - expect(page).toHaveTitle("job-%s", 3000)
  timing:
    action: webdriver:performance
    sessionID: %s
  interval:
    action: webdriver:performance
    sessionID: %s
    timeOrigin: $timing.TimeOrigin
    sinceMs: $timing.NowMs
  defer:
    action: webdriver:close
    sessionID: %s
`, name, address, name, server.URL, name, name, name, name, name)
		require.NoError(t, os.WriteFile(child, []byte(body), 0600))
		parent += fmt.Sprintf("    %s:\n      action: workflow:run\n      URL: %s\n      ':async': true\n      failOnAssertion: true\n", name, child)
	}
	file := filepath.Join(root, "parent.yaml")
	require.NoError(t, os.WriteFile(file, []byte(parent), 0600))
	var result workflow.RunResponse
	require.NoError(t, endly.Run(ctx, &workflow.RunRequest{URL: file, FailOnAssertion: true}, &result))
	require.Equal(t, int32(2), arrivals.Load())
	ids, err := b.isolated.browser.command(t.Context(), "Target.getBrowserContexts", struct{}{})
	require.NoError(t, err)
	var contexts struct{ BrowserContextIDs []string }
	require.NoError(t, json.Unmarshal(ids, &contexts))
	require.ElementsMatch(t, []string{b.isolated.id, fresh.isolated.id}, contexts.BrowserContextIDs)
}
