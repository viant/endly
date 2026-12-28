package webdriver

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/viant/endly"
)

// PerformanceRequest reads a single page's Performance Timeline. All relative
// times are in milliseconds since its time origin, including SinceMs.
type PerformanceRequest struct {
	SessionID        string
	NamePrefix       string
	DetailFields     []string
	IncludeResources bool
	SinceMs          float64
	TimeOrigin       float64
	MinMatches       int
	MatchDetail      map[string]string
	TimeoutMs        int
}

func (r *PerformanceRequest) Validate() error {
	if r.SessionID == "" {
		return fmt.Errorf("performance requires sessionID")
	}
	if r.SinceMs < 0 || r.TimeOrigin < 0 || r.MinMatches < 0 || r.TimeoutMs < 0 {
		return fmt.Errorf("performance times and match count must be nonnegative")
	}
	if r.SinceMs > 0 && r.TimeOrigin == 0 {
		return fmt.Errorf("sinceMs requires timeOrigin from the previous snapshot")
	}
	return nil
}

type PerformanceResponse struct {
	TimeOrigin float64
	NowMs      float64
	ElapsedMs  float64
	Matches    int
	Measures   []map[string]interface{}
	Resources  []map[string]interface{}
}

// Project scalar detail fields in the page. Never export a raw resource URL,
// query string, response body or an entire application-defined detail object.
const readPerformance = `
const [prefix,fields,includeResources,since,match] = arguments;
const now = performance.now();
const measures = [];
let matches = 0;
for (const entry of performance.getEntriesByType("measure")) {
  if (entry.startTime < since || !entry.name.startsWith(prefix)) continue;
  const detail = Object.create(null);
  for (const key of fields || []) {
    const value = entry.detail?.[key];
    if (["number","boolean","string"].includes(typeof value)) detail[key] = value;
  }
  if (Object.entries(match || {}).every(([k,v]) =>
      Object.hasOwn(entry.detail || {}, k) && String(entry.detail[k]) === v)) matches++;
  measures.push({name:entry.name, startTime:entry.startTime, duration:entry.duration, detail});
}
const resources = [];
if (includeResources) {
  for (const entry of performance.getEntriesByType("resource")) {
    if (entry.startTime < since) continue;
    const url = new URL(entry.name, location.href);
    if (!["https:", "http:"].includes(url.protocol)) continue;
    resources.push({path:url.pathname, sameOrigin:url.origin === location.origin,
      startTime:entry.startTime, requestStart:entry.requestStart, responseStart:entry.responseStart,
      responseEnd:entry.responseEnd, transferSize:entry.transferSize, encodedBodySize:entry.encodedBodySize,
      decodedBodySize:entry.decodedBodySize,
      serverTiming:(entry.serverTiming || []).map(t => ({name:t.name,duration:t.duration}))});
  }
}
return JSON.stringify({timeOrigin:performance.timeOrigin, nowMs:now, elapsedMs:now-since,
  matches, measures, resources});`

func (s *service) performance(ctx *endly.Context, r *PerformanceRequest) (*PerformanceResponse, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	session, err := s.session(ctx, r.SessionID)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(time.Duration(r.TimeoutMs) * time.Millisecond)
	args := []interface{}{r.NamePrefix, r.DetailFields, r.IncludeResources, r.SinceMs, r.MatchDetail}
	origin := r.TimeOrigin
	for {
		if err := ctx.Background().Err(); err != nil {
			return nil, err
		}
		session.mu.Lock()
		if session.driver == nil {
			session.mu.Unlock()
			return nil, fmt.Errorf("performance session is closed")
		}
		value, err := session.driver.ExecuteScript(readPerformance, args)
		session.mu.Unlock()
		if err != nil {
			return nil, err
		}
		raw, ok := value.(string)
		var snapshot PerformanceResponse
		if !ok || json.Unmarshal([]byte(raw), &snapshot) != nil || snapshot.TimeOrigin <= 0 || snapshot.ElapsedMs < 0 {
			return nil, fmt.Errorf("invalid performance snapshot")
		}
		if origin != 0 && origin != snapshot.TimeOrigin {
			return nil, fmt.Errorf("performance time origin changed during measurement")
		}
		origin = snapshot.TimeOrigin
		if snapshot.Matches >= r.MinMatches {
			return &snapshot, nil
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, fmt.Errorf("expected at least %d matching measures, found %d", r.MinMatches, snapshot.Matches)
		}
		if remaining > 25*time.Millisecond {
			remaining = 25 * time.Millisecond
		}
		select {
		case <-ctx.Background().Done():
			return nil, ctx.Background().Err()
		case <-time.After(remaining):
		}
	}
}
