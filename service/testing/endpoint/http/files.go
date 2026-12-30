package http

import (
	"fmt"
	"io/fs"
	"net/http"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

func (r *FileRoute) validate(host string) error {
	if r == nil {
		return nil
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsLoopback() {
		return fmt.Errorf("files require a literal loopback bind address")
	}
	if !strings.HasPrefix(r.Prefix, "/") || !strings.HasSuffix(r.Prefix, "/") ||
		!validFilePath(strings.TrimSuffix(strings.TrimPrefix(r.Prefix, "/"), "/")) ||
		strings.ContainsAny(r.Prefix, "?#%") {
		return fmt.Errorf("files require a dedicated URL prefix such as /files/")
	}
	if strings.TrimSpace(r.Directory) == "" || strings.Contains(r.Directory, "://") {
		return fmt.Errorf("files require a local directory")
	}
	for _, ext := range r.Extensions {
		if ext == "" || strings.ContainsAny(ext, "./\\:") {
			return fmt.Errorf("file extensions must be nonempty and omit the leading dot")
		}
	}
	return nil
}

func validFilePath(name string) bool {
	return fs.ValidPath(name) && !strings.ContainsAny(name, "\\:\x00") &&
		!strings.HasPrefix(name, ".") && !strings.Contains(name, "/.")
}

// Keep the directory handle and routing separate from the replay cursor.
// Replacing or appending recordings cannot grant access to another tree.
type fileHandler struct {
	route           FileRoute
	host, authority string
	root            *os.Root
	replay          http.Handler
}

func (r *FileRoute) open(host, authority string, replay http.Handler) (*fileHandler, error) {
	if err := r.validate(host); err != nil {
		return nil, err
	}
	dir, err := filepath.Abs(r.Directory)
	if err != nil || filepath.Dir(dir) == dir {
		return nil, fmt.Errorf("files require a directory below the filesystem root")
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("file directory must exist and cannot be a symlink")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	actual, err := root.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		_ = root.Close()
		return nil, fmt.Errorf("file directory changed while opening")
	}
	route := *r
	route.Extensions = slices.Clone(r.Extensions)
	return &fileHandler{route: route, host: host, authority: authority, root: root, replay: replay}, nil
}

func (h *fileHandler) matches(host string, route *FileRoute) bool {
	if h == nil || route == nil {
		return h == nil && route == nil
	}
	return h.host == host && h.route.Directory == route.Directory && h.route.Prefix == route.Prefix &&
		slices.Equal(h.route.Extensions, route.Extensions)
}

func (h *fileHandler) close() {
	if h != nil {
		_ = h.root.Close()
	}
}

func (h *fileHandler) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	name, matched := strings.CutPrefix(req.URL.Path, h.route.Prefix)
	if !matched {
		h.replay.ServeHTTP(w, req)
		return
	}
	// A browser reaching the listener through a different DNS authority
	// must not be able to read the files, even if it resolves to loopback.
	if req.Host != h.authority || !validFilePath(name) {
		http.NotFound(w, req)
		return
	}
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if len(h.route.Extensions) > 0 {
		ext := strings.TrimPrefix(path.Ext(name), ".")
		if !slices.ContainsFunc(h.route.Extensions, func(e string) bool { return strings.EqualFold(e, ext) }) {
			http.NotFound(w, req)
			return
		}
	}
	// Reject directories, symlinks and special files before opening. Check
	// the descriptor again in case a file was replaced during the lookup.
	info, err := h.root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, req)
		return
	}
	file, err := h.root.Open(name)
	if err != nil {
		http.NotFound(w, req)
		return
	}
	defer file.Close()
	actual, err := file.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(info, actual) {
		http.NotFound(w, req)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, req, name, actual.ModTime(), file)
}
