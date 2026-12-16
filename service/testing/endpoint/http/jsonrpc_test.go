package http

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/viant/toolbox/bridge"
)

type rpcTrip struct {
	request, response string
	status            int
}

func rpcFixtures(t *testing.T, records ...rpcTrip) *HTTPServerTrips {
	t.Helper()
	dir := t.TempDir()
	for i, record := range records {
		for template, value := range map[string]any{
			DefaultRequestTemplate: bridge.HttpRequest{Method: "POST", URL: "/rpc", Body: record.request},
			DefaultResponseTemplate: bridge.HttpResponse{Code: record.status, Body: record.response,
				Header: http.Header{"Content-Type": {"application/json"}, "Content-Length": {"9999"}}},
		} {
			data, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf(template, i)), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return &HTTPServerTrips{BaseDirectory: dir, IndexKeys: []string{MethodKey, URLKey, JSONRPCKey}}
}

func replayRPC(t *testing.T, trips *HTTPServerTrips) func(string) *httptest.ResponseRecorder {
	t.Helper()
	if err := trips.Init(DefaultRequestTemplate, DefaultResponseTemplate); err != nil {
		t.Fatal(err)
	}
	h := &httpHandler{running: 1}
	h.handler = getServerHandler(&http.Server{}, h, trips)
	return func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/rpc", strings.NewReader(body)))
		return w
	}
}

func TestJSONRPCMatchesOnlyTopLevelIDAndReplaysInOrder(t *testing.T) {
	first := `{"jsonrpc":"2.0","method":"items/get","params":{"args":{"id":9007199254740993,"name":"a"},"fields":["a","b"]},"id":1}`
	second := `{ "params": {"fields":["a","b"],"args":{"name":"a","id":9007199254740993}}, "id":"recorded","method":"items/get","jsonrpc":"2.0" }`
	result := `{ "id" : 1 , "result":{"id":1,"total":9007199254740993,"text":"id:1"}, "jsonrpc":"2.0" }`
	failure := `{"error":{"code":-32000,"message":"failure","data":{"id":"recorded"}},"jsonrpc":"2.0","id":"recorded"}`
	trips := rpcFixtures(t,
		rpcTrip{first, result, 200},
		rpcTrip{"base64:" + base64.StdEncoding.EncodeToString([]byte(second)), "base64:" + base64.StdEncoding.EncodeToString([]byte(failure)), 409})
	send := replayRPC(t, trips)
	if len(trips.Trips) != 1 {
		t.Fatalf("wanted one conversation, got %d", len(trips.Trips))
	}
	for _, other := range []string{
		strings.Replace(first, "9007199254740993", "9007199254740992", 1),
		strings.Replace(first, "items/get", "items/set", 1),
		strings.Replace(first, `"a","b"`, `"b","a"`, 1),
		strings.Replace(first, `"id":1`, `"extra":true,"id":1`, 1),
		strings.Replace(first, `,"id":1`, "", 1),
	} {
		if w := send(other); w.Code != 404 {
			t.Errorf("unexpected response %d for %s", w.Code, other)
		}
	}
	const large = "184467440737095516170"
	w := send(strings.Replace(second, `"recorded"`, large, 1))
	if w.Code != 200 || w.Body.String() != strings.Replace(result, " : 1 ", " : "+large+" ", 1) {
		t.Fatalf("unexpected first response %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("Content-Length") == "9999" || w.Header().Get("Content-Type") != "application/json" {
		t.Fatal(w.Header())
	}
	const id = `"a\"b\\c"`
	w = send(strings.Replace(first, `"id":1`, `"id":`+id, 1))
	if w.Code != 409 || w.Body.String() != strings.TrimSuffix(failure, `"recorded"}`)+id+"}" {
		t.Fatalf("unexpected error response %d %s", w.Code, w.Body.String())
	}
	if w = send(first); w.Code != 404 {
		t.Fatal("exhausted sequence replayed")
	}
	for _, group := range trips.Trips {
		if group.Responses[0].Body != result {
			t.Fatal("mutated recorded response")
		}
	}
}

func TestJSONRPCSeparatesNotificationsAndRejectsMalformedRequests(t *testing.T) {
	const notify = `{"jsonrpc":"2.0","method":"sync"}`
	const request = `{"jsonrpc":"2.0","method":"sync","id":42}`
	const response = `{"jsonrpc":"2.0","result":null,"id":42}`
	trips := rpcFixtures(t, rpcTrip{request, response, 200}, rpcTrip{notify, "", 202})
	send := replayRPC(t, trips)
	for _, invalid := range []string{
		"", "null", "[]", "[ " + request + " ]", request + request, request + " trailing", request[:len(request)-1],
		`{"id":42,"method":"sync"}`, `{"id":42,"jsonrpc":"1.0","method":"sync"}`,
		`{"jsonrpc":"2.0","id":42}`, `{"jsonrpc":"2.0","id":42,"method":1}`,
		`{"jsonrpc":"2.0","method":"sync","params":"bad","id":42}`,
		`{"jsonrpc":"2.0","method":"sync","id":1,"id":2}`,
		`{"jsonrpc":"2.0","method":"sync","id":true}`,
		`{"jsonrpc":"2.0","method":"sync","id":{}}`,
		`{"jsonrpc":"2.0","method":"sync","id":[]}`,
	} {
		if w := send(invalid); w.Code != 400 || strings.Contains(w.Body.String(), "result") {
			t.Errorf("malformed request %q: %d %s", invalid, w.Code, w.Body.String())
		}
	}
	if w := send(notify); w.Code != 202 || w.Body.Len() != 0 {
		t.Fatal("notification received RPC response")
	}
	if w := send(notify); w.Code != 404 {
		t.Fatal("notification consumed a call")
	}
	if w := send(request); w.Code != 200 || w.Body.String() != response {
		t.Fatalf("call not retained: %s", w.Body.String())
	}
}

func TestJSONRPCRotationIsRequestScoped(t *testing.T) {
	const request = `{"jsonrpc":"2.0","method":"ping","id":0}`
	const response = `{"jsonrpc":"2.0","id":0,"result":true}`
	trips := rpcFixtures(t, rpcTrip{request, response, 200})
	trips.Rotate = true
	send := replayRPC(t, trips)
	var wg sync.WaitGroup
	for _, id := range []string{`"42"`, `42`, `"opaque"`, `""`, `0`, `-42`, `null`, `1e30`} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := send(strings.Replace(request, ":0", ":"+id, 1))
			if w.Code != 200 || w.Body.String() != strings.Replace(response, ":0", ":"+id, 1) {
				t.Errorf("response for %s: %d %s", id, w.Code, w.Body.String())
			}
		}()
	}
	wg.Wait()
}

func TestJSONRPCInvalidRecordingsAndOptIn(t *testing.T) {
	const request = `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	const response = `{"jsonrpc":"2.0","id":1,"result":{}}`
	for _, record := range []rpcTrip{
		{request, `{"jsonrpc":"2.0","result":{}}`, 200},
		{request, `{"jsonrpc":"2.0","id":1,"result":{},"error":{}}`, 200},
		{request, "invalid", 200},
		{`{"jsonrpc":"2.0","method":"ping"}`, response, 200},
		{"", response, 200},
	} {
		if err := rpcFixtures(t, record).Init(DefaultRequestTemplate, DefaultResponseTemplate); err == nil {
			t.Errorf("accepted invalid recording %+v", record)
		}
	}
	trips := rpcFixtures(t, rpcTrip{request, response, 200})
	trips.IndexKeys = []string{BodyKey, JSONRPCKey}
	if err := trips.Init(DefaultRequestTemplate, DefaultResponseTemplate); err == nil {
		t.Fatal("conflicting body indexes accepted")
	}
	trips.IndexKeys = []string{MethodKey, URLKey, BodyKey}
	send := replayRPC(t, trips)
	if w := send(strings.Replace(request, ":1", ":2", 1)); w.Code != 404 {
		t.Fatal("ordinary Body ignored ID")
	}
	if w := send(request); w.Code != 200 || w.Body.String() != response {
		t.Fatal("ordinary Body replay changed")
	}
}
