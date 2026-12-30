package http

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/viant/endly"
)

func replayFixture(t *testing.T, uri string, delays ...int64) string {
	t.Helper()
	dir := t.TempDir()
	for i, delay := range delays {
		// One-based numbering is also supported by the original bridge.
		req := fmt.Sprintf(`{"Method":"GET","URL":%q}`, uri)
		res := fmt.Sprintf(`{"Code":200,"Body":"reply-%d","DelayMs":%d}`, i, delay)
		require.NoError(t, os.WriteFile(filepath.Join(dir, fmt.Sprintf(DefaultRequestTemplate, i+1)), []byte(req), 0600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, fmt.Sprintf(DefaultResponseTemplate, i+1)), []byte(res), 0600))
	}
	return dir
}

func TestEndpointCountIsReadOnly(t *testing.T) {
	const first = "/item?a=1"
	const second = "/item?a=2"
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	ctx := endly.New().NewContext(nil)
	t.Cleanup(ctx.Close)
	svc := New().(*service)
	route := func(url string) *CountRequest { return &CountRequest{Port: port, Method: "GET", URL: url} }
	count := func(url string) *CountResponse {
		t.Helper()
		result := svc.Run(ctx, route(url))
		require.NoError(t, result.Err)
		return result.Response.(*CountResponse)
	}
	start := func(dir string, rotate bool) error {
		return svc.Run(ctx, &ListenRequest{Port: port, Host: "127.0.0.1", Replace: true,
			BaseDirectory: dir, Rotate: rotate, IndexKeys: []string{MethodKey, URLKey}}).Err
	}
	require.Error(t, svc.Run(ctx, route(first)).Err)
	records := replayFixture(t, first, 0, 0)
	require.NoError(t, start(records, true))
	serve := func(url string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		svc.servers[port].Handler.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		return w
	}
	require.Error(t, svc.Run(ctx, route(second)).Err)
	require.Zero(t, count(first).Count)
	require.Equal(t, "reply-0", serve(first).Body.String())
	frozen := count(first)
	require.Equal(t, uint64(1), count(first).Count)
	require.Equal(t, "reply-1", serve(first).Body.String())
	require.Equal(t, "reply-0", serve(first).Body.String())
	require.Equal(t, uint64(1), frozen.Count)
	require.NoError(t, svc.Run(ctx, &AppendRequest{Port: port, BaseDirectory: replayFixture(t, second, 0)}).Err)
	require.Zero(t, count(second).Count)
	require.Equal(t, 200, serve(second).Code)
	require.Equal(t, uint64(3), count(first).Count)
	require.Equal(t, uint64(1), count(second).Count)
	require.NoError(t, svc.Run(ctx, &AppendRequest{Port: port, BaseDirectory: records}).Err)
	require.Zero(t, count(first).Count)
	require.Equal(t, uint64(1), count(second).Count)
	require.Error(t, start(replayFixture(t, first, -1), true))
	require.Error(t, start(replayFixture(t, first, 1<<62), true))
	require.Equal(t, uint64(1), count(second).Count)
	require.NoError(t, start(records, false))
	require.Error(t, svc.Run(ctx, route(second)).Err)
	require.Equal(t, 200, serve(first).Code)
	require.Equal(t, 200, serve(first).Code)
	require.Equal(t, 404, serve(first).Code)
	require.Equal(t, uint64(3), count(first).Count)
	require.NoError(t, start(records, true))
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w := serve(first); w.Code != 200 {
				t.Errorf("status %d", w.Code)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, uint64(20), count(first).Count)
}

func TestDelayedResponseDoesNotBlockOtherRequests(t *testing.T) {
	const uri = "/work"
	trips := &HTTPServerTrips{BaseDirectory: replayFixture(t, uri, 30000, 0), IndexKeys: []string{MethodKey, URLKey}}
	require.NoError(t, trips.Init(DefaultRequestTemplate, DefaultResponseTemplate))
	h := &httpHandler{running: 1}
	h.handler = getServerHandler(&http.Server{}, h, trips)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	send := func(ctx context.Context) <-chan string {
		done := make(chan string, 1)
		go func() {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", uri, nil).WithContext(ctx))
			done <- w.Body.String()
		}()
		return done
	}
	delayed := send(ctx)
	group := trips.Trips["GET,"+uri]
	require.Eventually(t, func() bool {
		trips.Mutex.Lock()
		defer trips.Mutex.Unlock()
		return group.Index == 1
	}, time.Second, time.Millisecond)
	require.Equal(t, uint64(1), group.attempts.Load())
	select {
	case response := <-send(context.Background()):
		require.Equal(t, "reply-1", response)
	case <-time.After(2 * time.Second):
		t.Fatal("delayed reply held the replay cursor lock")
	}
	cancel()
	select {
	case response := <-delayed:
		require.Empty(t, response)
	case <-time.After(2 * time.Second):
		t.Fatal("cancellation did not interrupt delay")
	}
	require.Equal(t, uint64(2), group.attempts.Load())
}
