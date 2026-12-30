package http

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/viant/endly"
)

func TestFileAndCountActionDecoding(t *testing.T) {
	ctx := endly.New().NewContext(nil)
	t.Cleanup(ctx.Close)
	listen, err := ctx.NewRequest(ServiceID, "listen", map[string]any{
		"host": "127.0.0.1", "port": 8000,
		"files": map[string]any{"prefix": "/files/", "directory": "fixtures", "extensions": []any{"txt", "png"}},
	})
	require.NoError(t, err)
	require.Equal(t, &FileRoute{Directory: "fixtures", Prefix: "/files/", Extensions: []string{"txt", "png"}}, listen.(*ListenRequest).Files)
	count, err := ctx.NewRequest(ServiceID, "count", map[string]any{"port": 8000, "method": "GET", "url": "/check?q=1"})
	require.NoError(t, err)
	require.Equal(t, &CountRequest{Port: 8000, Method: "GET", URL: "/check?q=1"}, count)
}

func TestFileRouteScope(t *testing.T) {
	dir := t.TempDir()
	route := FileRoute{Directory: dir, Prefix: "/files/"}
	for _, host := range []string{"", "0.0.0.0", "::", "localhost", "192.0.2.1"} {
		require.Error(t, route.validate(host), host)
	}
	for _, prefix := range []string{"", "/", "/files", "files/", "/a//", "/../", "/a/./", "/a%2fb/", "/a\\b/"} {
		r := route
		r.Prefix = prefix
		require.Error(t, r.validate("127.0.0.1"), prefix)
	}
	for _, directory := range []string{"", "/", "https://example.org/", filepath.Join(dir, "missing")} {
		r := route
		r.Directory = directory
		_, err := r.open("::1", "[::1]:8080", http.NotFoundHandler())
		require.Error(t, err, directory)
	}
	require.NoError(t, route.validate("::1"))
	route.Extensions = []string{""}
	require.Error(t, route.validate("127.0.0.1"))
}

func TestFileRouteRejectsEscapeAndWrites(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "public")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(parent, "outside.txt"), []byte("unserved"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.txt"), []byte("original"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".private.txt"), []byte("hidden"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file.json"), []byte("{}"), 0600))
	require.NoError(t, os.Symlink("../outside.txt", filepath.Join(dir, "link.txt")))
	require.NoError(t, os.Symlink("..", filepath.Join(dir, "out")))
	require.NoError(t, os.Symlink(dir, filepath.Join(parent, "alias")))
	const authority = "127.0.0.1:8080"
	route := FileRoute{Directory: filepath.Join(parent, "alias"), Prefix: "/files/", Extensions: []string{"txt"}}
	_, err := route.open("127.0.0.1", authority, http.NotFoundHandler())
	require.Error(t, err)
	route.Directory = dir
	handler, err := route.open("127.0.0.1", authority, http.NotFoundHandler())
	require.NoError(t, err)
	defer handler.close()
	request := func(method, path, host string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		r.Host = host
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{
		"/files/", "/files/sub", "/files/sub/", "/files/.private.txt", "/files/file.json",
		"/files/../outside.txt", "/files/%2E%2E%2Foutside.txt", "/files/..%5Coutside.txt",
		"/files//file.txt", "/files/link.txt", "/files/out/outside.txt", "/files2/file.txt",
	} {
		resp := request("GET", path, authority)
		require.Equal(t, http.StatusNotFound, resp.Code, path)
		require.Empty(t, resp.Header().Get("Location"))
		require.NotContains(t, resp.Body.String(), dir)
	}
	require.Equal(t, 404, request("GET", "/files/file.txt", "other.example:8080").Code)
	for _, method := range []string{"PUT", "POST", "DELETE", "PATCH"} {
		resp := request(method, "/files/file.txt", authority)
		require.Equal(t, http.StatusMethodNotAllowed, resp.Code)
		require.Equal(t, "GET, HEAD", resp.Header().Get("Allow"))
	}
	require.Equal(t, "original", request("GET", "/files/file.txt", authority).Body.String())
}

func TestListenFilesReplayAndCleanup(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	base := "http://" + listener.Addr().String()
	require.NoError(t, listener.Close())
	ctx := endly.New().NewContext(nil)
	t.Cleanup(ctx.Close)
	svc := New().(*service)
	dir := t.TempDir()
	route := FileRoute{Prefix: "/media/", Directory: dir, Extensions: []string{"png"}}
	start := func(files *FileRoute, replay string, replace bool) error {
		return svc.Run(ctx, &ListenRequest{Port: port, Host: "127.0.0.1", Files: files,
			BaseDirectory: replay, Replace: replace, IndexKeys: []string{MethodKey, URLKey}}).Err
	}
	require.NoError(t, start(&route, "", false))
	h := svc.servers[port].files
	client := &http.Client{Timeout: 2 * time.Second}
	request := func(method, path string, headers http.Header, code int, body string) http.Header {
		t.Helper()
		req, err := http.NewRequest(method, base+path, nil)
		require.NoError(t, err)
		req.Header = headers
		res, err := client.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		require.Equal(t, code, res.StatusCode)
		require.Equal(t, body, string(data))
		return res.Header
	}
	const url = "/media/images/image.PNG"
	request("GET", url, nil, 404, "404 page not found\n")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "images"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "images", "image.PNG"), []byte("123456"), 0600))
	headers := request("HEAD", url, nil, 200, "")
	require.Equal(t, "image/png", headers.Get("Content-Type"))
	require.Equal(t, "6", headers.Get("Content-Length"))
	require.NotEmpty(t, headers.Get("Last-Modified"))
	request("GET", url+"?v=1", nil, 200, "123456")
	request("GET", url, http.Header{"If-Modified-Since": {headers.Get("Last-Modified")}}, 304, "")
	request("GET", url, http.Header{"Range": {"bytes=2-3"}}, 206, "34")

	replay := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(replay, "00-req.json"), []byte(`{"Method":"GET","URL":"/ping"}`), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(replay, "00-resp.json"), []byte(`{"Code":200,"Body":"pong"}`), 0600))
	require.NoError(t, svc.Run(ctx, &AppendRequest{Port: port, BaseDirectory: replay}).Err)
	request("GET", "/ping", nil, 200, "pong")
	require.NoError(t, start(&route, replay, true))
	request("GET", "/ping", nil, 200, "pong")
	require.Error(t, start(nil, replay, false))
	require.Error(t, start(&FileRoute{Prefix: "/media/", Directory: t.TempDir()}, replay, true))
	request("GET", url, nil, 200, "123456")
	require.NoError(t, svc.Run(ctx, &ShutdownRequest{Port: port}).Err)
	_, err = h.root.Stat(".")
	require.ErrorIs(t, err, os.ErrClosed)
	require.NoError(t, start(&route, "", false))
	h = svc.servers[port].files
	request("GET", url, nil, 200, "123456")
	ctx.Close()
	_, err = h.root.Stat(".")
	require.ErrorIs(t, err, os.ErrClosed)
}
