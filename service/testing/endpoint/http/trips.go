package http

import (
	"fmt"
	"slices"
	"sync"

	"github.com/viant/toolbox/bridge"
)

// HTTPServerTrips represents http trips
type HTTPServerTrips struct {
	BaseDirectory string
	Rotate        bool
	Trips         map[string]*HTTPResponses
	IndexKeys     []string
	Mutex         *sync.Mutex
}

func (t *HTTPServerTrips) loadTripsIfNeeded(reqTemplate string, respTemplate string) error {
	if t.BaseDirectory != "" {
		t.Trips = make(map[string]*HTTPResponses)
		httpTrips, err := bridge.ReadRecordedHttpTripsWithTemplate(t.BaseDirectory, reqTemplate, respTemplate)
		if err != nil {
			return err
		}
		if len(httpTrips) == 0 {
			return fmt.Errorf("http capautre directory was empty %v", t.BaseDirectory)
		}
		for i, trip := range httpTrips {
			var idx requestIndex
			key, err := idx.key(t.IndexKeys, trip.Request)
			if err != nil {
				return fmt.Errorf("failed to build request key for recording %d: %w", i, err)
			}

			if _, has := t.Trips[key]; !has {
				t.Trips[key] = &HTTPResponses{
					Request:   trip.Request,
					Responses: make([]*bridge.HttpResponse, 0),
				}
			}
			group := t.Trips[key]
			if idx.jsonRPC {
				reply, err := prepareRPCResponse(trip.Response.Body, idx.id != nil)
				if err != nil {
					return fmt.Errorf("invalid JSON-RPC response for recording %d: %w", i, err)
				}
				group.rpcBodies = append(group.rpcBodies, reply)
			}
			group.Responses = append(group.Responses, trip.Response)
		}
	}
	return nil
}

// Init initialises trips
func (t *HTTPServerTrips) Init(requestTemplate string, respTemplate string) error {
	if i := slices.Index(t.IndexKeys, JSONRPCKey); i >= 0 &&
		(slices.Contains(t.IndexKeys, BodyKey) || slices.Contains(t.IndexKeys[i+1:], JSONRPCKey)) {
		return fmt.Errorf("JSONRPC must be the only body index")
	}
	if t.Mutex == nil {
		t.Mutex = &sync.Mutex{}
	}
	err := t.loadTripsIfNeeded(requestTemplate, respTemplate)
	if err != nil {
		return fmt.Errorf("failed to load trips: %w", err)
	}
	return nil
}
