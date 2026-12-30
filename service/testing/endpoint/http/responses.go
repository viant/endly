package http

import (
	"sync/atomic"
	"time"

	"github.com/viant/toolbox/bridge"
)

// HTTPResponses represents HTTPResponses
type HTTPResponses struct {
	Request   *bridge.HttpRequest
	Responses []*bridge.HttpResponse
	Index     uint32
	rpcBodies []rpcResponse
	delays    []time.Duration
	attempts  atomic.Uint64
}
