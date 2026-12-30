package http

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/viant/toolbox/bridge"
)

// Keep the bridge recording format and extend only Endly's response metadata.
type recordedResponse struct {
	bridge.HttpResponse
	DelayMs *int64
}

// Recorder sequences may start at zero or one. The first gap ends the sequence.
func loadRecords[T any](dir, template string) ([]*T, error) {
	if !strings.Contains(template, "%") {
		return nil, fmt.Errorf("expected a numbered recording template")
	}
	var records []*T
	for i := 0; ; i++ {
		name := filepath.Join(dir, fmt.Sprintf(template, i))
		data, err := os.ReadFile(name)
		if os.IsNotExist(err) {
			if i == 0 {
				continue
			}
			return records, nil
		}
		if err != nil {
			return nil, err
		}
		record := new(T)
		if err := json.Unmarshal(data, record); err != nil {
			return nil, fmt.Errorf("decode recording %s: %w", name, err)
		}
		records = append(records, record)
	}
}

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
		requests, err := loadRecords[bridge.HttpRequest](t.BaseDirectory, reqTemplate)
		if err != nil {
			return err
		}
		responses, err := loadRecords[recordedResponse](t.BaseDirectory, respTemplate)
		if err != nil {
			return err
		}
		if len(requests) != len(responses) {
			return fmt.Errorf("recording count mismatch: %d requests, %d responses", len(requests), len(responses))
		}
		if len(requests) == 0 {
			return fmt.Errorf("HTTP capture directory was empty %v", t.BaseDirectory)
		}
		for i, request := range requests {
			response := responses[i]
			delay := time.Duration(-1)
			if ms := response.DelayMs; ms != nil {
				if *ms < 0 || *ms > math.MaxInt64/int64(time.Millisecond) {
					return fmt.Errorf("invalid DelayMs at recording %d", i)
				}
				delay = time.Duration(*ms) * time.Millisecond
			}
			var idx requestIndex
			key, err := idx.key(t.IndexKeys, request)
			if err != nil {
				return fmt.Errorf("failed to build request key for recording %d: %w", i, err)
			}

			if _, has := t.Trips[key]; !has {
				t.Trips[key] = &HTTPResponses{
					Request:   request,
					Responses: make([]*bridge.HttpResponse, 0),
				}
			}
			group := t.Trips[key]
			if idx.jsonRPC {
				reply, err := prepareRPCResponse(response.Body, idx.id != nil)
				if err != nil {
					return fmt.Errorf("invalid JSON-RPC response for recording %d: %w", i, err)
				}
				group.rpcBodies = append(group.rpcBodies, reply)
			}
			group.Responses = append(group.Responses, &response.HttpResponse)
			group.delays = append(group.delays, delay)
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
