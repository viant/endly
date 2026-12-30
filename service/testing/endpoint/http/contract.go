package http

import (
	"errors"
	"sync"
)

// ListenRequest represent HTTP endpoint listen request
type ListenRequest struct {
	Host             string `description:"optional bind host; use 127.0.0.1 for local mocks; empty preserves all-interface binding"`
	Port             int
	Rotate           bool
	Replace          bool       `description:"replace recorded trips and reset replay positions on an existing listener; default false preserves idempotent reuse; bind host cannot change"`
	RequestTemplate  string     `description:"request file loading template, default: %02d-req.json"`
	ResponseTemplate string     `description:"response file loading template, default: %02d-resp.json"`
	BaseDirectory    string     `description:"directory with recorded HTTP requests and responses"`
	IndexKeys        []string   `description:"recorded request matching keys, default Method,URL,Body,Cookie,Content-Type. Use JSONRPC instead of Body to correlate JSON-RPC 2.0 IDs"`
	Files            *FileRoute `description:"optional read-only directory served under an explicit prefix on a loopback IP listener"`
}

// FileRoute reserves a URL subtree for local files on a loopback listener.
type FileRoute struct {
	Prefix     string   `description:"URL path beginning and ending with a slash, for example /media/"`
	Directory  string   `description:"local directory containing regular files"`
	Extensions []string `description:"optional file extension allowlist without leading dots"`
}

// ListenResponse represents HTTP endpoint listen response with indexed trips
type ListenResponse struct {
	Trips map[string]*HTTPResponses
}

func (r *ListenRequest) Init() error {
	if r.RequestTemplate == "" {
		r.RequestTemplate = DefaultRequestTemplate
	}
	if r.ResponseTemplate == "" {
		r.ResponseTemplate = DefaultResponseTemplate
	}
	return nil
}

// Validate checks if request is valid.
func (r ListenRequest) Validate() error {
	if r.Port == 0 {
		return errors.New("port was empty")
	}
	return r.Files.validate(r.Host)
}

// AsHTTPServerTrips return a new HTTP trips.
func (r ListenRequest) AsHTTPServerTrips() *HTTPServerTrips {
	if len(r.IndexKeys) == 0 {
		r.IndexKeys = []string{MethodKey, URLKey, BodyKey, CookieKey, ContentTypeKey}
	}
	return &HTTPServerTrips{
		Rotate:        r.Rotate,
		BaseDirectory: r.BaseDirectory,
		Trips:         make(map[string]*HTTPResponses),
		IndexKeys:     r.IndexKeys,
		Mutex:         &sync.Mutex{},
	}
}

// ShutdownRequest represent http endpoint shutdown request
type ShutdownRequest struct {
	Port int
}

// CountRequest reads the attempts for a declared method and exact request URI.
type CountRequest struct {
	Port   int
	Method string
	URL    string `description:"exact path and query string, including the leading slash"`
}

type CountResponse struct {
	Count uint64
}

type AppendRequest struct {
	Port          int
	BaseDirectory string `required:"true" description:"location with replay files (could be generate by https://github.com/viant/toolbox/blob/master/bridge/http_bridge_recording_util.go#L81"`
}

// Validate checks if request is valid.
func (r AppendRequest) Validate() error {
	if r.BaseDirectory == "" {
		return errors.New("baseDirectory was empty")
	}
	if r.Port == 0 {
		return errors.New("port was empty")
	}
	return nil
}

// ListenResponse represents HTTP endpoint listen response with indexed trips
type AppendResponse struct {
	Trips map[string]*HTTPResponses
}

// AsHTTPServerTrips return a new HTTP trips.
func (r AppendRequest) AsHTTPServerTrips(rotate bool, indexKeys []string) *HTTPServerTrips {

	return &HTTPServerTrips{
		Rotate:        rotate,
		BaseDirectory: r.BaseDirectory,
		Trips:         make(map[string]*HTTPResponses),
		IndexKeys:     indexKeys,
		Mutex:         &sync.Mutex{},
	}
}
