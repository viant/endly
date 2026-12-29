package webdriver

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

type cdpParameterRecorder struct {
	method string
	params map[string]interface{}
	result json.RawMessage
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

		// Reusing the driver's buffer must not corrupt the captured response.
		recorder.result[0] = '!'
		encoded, err := json.Marshal(response.Data)
		require.NoError(t, err)
		require.JSONEq(t, `{"command":`+payload+`}`, string(encoded))
	}
}

func TestEmptyCDPResultIsAbsent(t *testing.T) {
	for _, raw := range []json.RawMessage{nil, {}} {
		response := &ServiceCallResponse{Data: make(map[string]interface{})}
		require.False(t, (&service{}).addResultIfPresent([]interface{}{raw}, response.Data, "command"))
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
