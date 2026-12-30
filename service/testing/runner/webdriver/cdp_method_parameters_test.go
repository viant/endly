package webdriver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tebeka/selenium"
	"github.com/viant/endly"
	"github.com/viant/endly/service/workflow"
)

type cdpParameterRecorder struct {
	selenium.WebDriver
	method string
	params map[string]interface{}
	result json.RawMessage
}

func TestCDPCommandWorkflowResult(t *testing.T) {
	ctx := endly.New().NewContext(nil)
	defer ctx.Close()
	const payload = `{"root":{"nodeId":42,"children":[{"nodeId":9007199254740993,"fraction":0.1234567890123456789}]},"empty":[],"success":true}`
	driver := &cdpParameterRecorder{result: json.RawMessage(payload)}
	putSession(ctx, "mock", &Session{SessionID: "mock", Browser: ChromeBrowser, Backend: "cdp", driver: driver})
	file := filepath.Join(t.TempDir(), "cdp.yaml")
	require.NoError(t, os.WriteFile(file, []byte(`pipeline:
  command:
    action: webdriver:run
    sessionID: mock
    autoStart: false
    actions:
      - key: result
        calls:
          - method: CDPCommand
            parameters: [DOM.getDocument, {depth: 1}]
  read:
    action: nop
    init:
      - {name: node, from: command.Data.result.root.nodeId, required: true}
      - {name: child, from: 'command.Data.result.root.children[0].nodeId', required: true}
post:
  - {name: result, from: command.Data.result, required: true}
  - {name: nodeID, value: '$AsInt($node)'}
  - {name: childID, from: child, required: true}
`), 0600))
	var response workflow.RunResponse
	require.NoError(t, endly.Run(ctx, &workflow.RunRequest{URL: file, FailOnAssertion: true}, &response))
	require.Equal(t, "DOM.getDocument", driver.method)
	require.EqualValues(t, 42, response.Data["nodeID"])
	require.Equal(t, json.Number("9007199254740993"), response.Data["childID"])
	driver.result[0] = '!'
	encoded, err := json.Marshal(response.Data["result"])
	require.NoError(t, err)
	require.JSONEq(t, payload, string(encoded))
	require.Contains(t, string(encoded), "9007199254740993")
	require.Contains(t, string(encoded), "0.1234567890123456789")
}

func (r *cdpParameterRecorder) CDPCommand(method string, params map[string]interface{}) (json.RawMessage, error) {
	r.method, r.params = method, params
	return r.result, nil
}

func TestCDPCommandJSONResult(t *testing.T) {
	for _, payload := range []string{`{}`, `{"success":true}`} {
		recorder := &cdpParameterRecorder{result: json.RawMessage(payload)}
		response := &ServiceCallResponse{Data: make(map[string]interface{})}
		call := &MethodCall{Method: "CDPCommand", Parameters: []interface{}{"Network.enable", map[string]interface{}{}}}
		require.NoError(t, (&service{}).call(nil, recorder, call, response, "command"))
		require.IsType(t, map[string]interface{}{}, response.Data["command"])

		// Reusing the driver's buffer must not corrupt the captured response.
		recorder.result[0] = '!'
		encoded, err := json.Marshal(response.Data)
		require.NoError(t, err)
		require.JSONEq(t, `{"command":`+payload+`}`, string(encoded))
		encoded, err = json.Marshal(response.Result[0])
		require.NoError(t, err)
		require.JSONEq(t, payload, string(encoded))
	}
}

func TestCDPCommandRejectsInvalidResult(t *testing.T) {
	for _, payload := range []string{`{"token":"sensitive"`, `{} {}`, `null`, `[]`, `"text"`, `false`, `42`, "{\"text\":\"\xff\"}"} {
		recorder := &cdpParameterRecorder{result: json.RawMessage(payload)}
		response := &ServiceCallResponse{Data: make(map[string]interface{})}
		call := &MethodCall{Method: "CDPCommand", Parameters: []interface{}{"Network.enable", map[string]interface{}{}}}
		err := (&service{}).call(nil, recorder, call, response, "command")
		require.ErrorContains(t, err, "expected a JSON object")
		require.NotContains(t, err.Error(), "sensitive")
		require.Empty(t, response.Data)
		require.Nil(t, response.Result[0])
	}
}

func TestEmptyCDPResultIsAbsent(t *testing.T) {
	for _, raw := range []json.RawMessage{nil, {}} {
		response := &ServiceCallResponse{Data: make(map[string]interface{})}
		require.False(t, (&service{}).addResultIfPresent([]interface{}{raw}, response.Data, "command"))
		call := &MethodCall{Method: "CDPCommand", Parameters: []interface{}{"Network.enable", map[string]interface{}{}}}
		require.NoError(t, (&service{}).call(nil, &cdpParameterRecorder{result: raw}, call, response, "command"))
		require.Nil(t, response.Result[0])
		require.Empty(t, response.Data)
	}
}

func TestCallMethodCDPEmptyWorkflowObject(t *testing.T) {
	for _, params := range []interface{}{map[string]interface{}{}, []interface{}{}} {
		recorder := &cdpParameterRecorder{}
		original := []interface{}{"Network.clearBrowserCache", params}
		response := &ServiceCallResponse{}
		require.NoError(t, (&service{}).callMethod(recorder, "CDPCommand", response, original))
		require.Equal(t, "Network.clearBrowserCache", recorder.method)
		require.NotNil(t, recorder.params)
		require.Empty(t, recorder.params)
		require.IsType(t, params, original[1], "normalization must not mutate the authored call")
	}
}

func TestCallMethodCDPParameters(t *testing.T) {
	recorder := &cdpParameterRecorder{}
	params := map[string]interface{}{"cacheDisabled": true}
	require.NoError(t, (&service{}).callMethod(recorder, "CDPCommand", &ServiceCallResponse{}, []interface{}{"Network.setCacheDisabled", params}))
	require.Equal(t, params, recorder.params)
	require.Error(t, (&service{}).callMethod(recorder, "CDPCommand", &ServiceCallResponse{}, []interface{}{"Network.clearBrowserCache", []interface{}{1}}))
}
