package http

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/viant/endly"
	"github.com/viant/toolbox/data"
)

func TestResponseCookiesStayWithSender(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "session", Value: r.URL.Path[1:]})
	}))
	defer server.Close()
	parent := newContextWithState(map[string]interface{}{
		"cookies": data.Map{"seed": "inherited", "session": "parent"},
	})
	defer parent.Close()
	s := newServiceForTest()
	send := func(ctx *endly.Context, id string) error {
		_, err := s.send(ctx, &SendRequest{Requests: []*Request{
			{Method: "GET", URL: server.URL + "/" + id},
		}})
		return err
	}
	child := parent.Clone()
	if err := send(child, "child"); err != nil {
		t.Fatal(err)
	}
	if got := parent.Expand("$cookies.session"); got != "parent" {
		t.Fatalf("child changed parent's session to %q", got)
	}
	// Explicit shared-state scopes are synchronous and still publish updates.
	if err := send(child.CloneWithSharedState(), "next"); err != nil {
		t.Fatal(err)
	}
	if got := child.Expand("$cookies.session"); got != "next" {
		t.Fatalf("shared scope lost session update: %q", got)
	}
	var workers [8]*endly.Context
	for i := range workers {
		workers[i] = parent.Clone()
		workers[i].MakeAsyncSafe()
	}
	var wg sync.WaitGroup
	for i, worker := range workers {
		wg.Go(func() {
			if err := send(worker, fmt.Sprintf("worker%d", i)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	for i, worker := range workers {
		if got := worker.Expand("$cookies.session"); got != fmt.Sprintf("worker%d", i) {
			t.Errorf("worker %d got session %q", i, got)
		}
		if got := worker.Expand("$cookies.seed"); got != "inherited" {
			t.Errorf("worker %d lost inherited cookie", i)
		}
	}
	if got := parent.Expand("$cookies.session"); got != "parent" {
		t.Fatalf("worker changed parent's session to %q", got)
	}
}
