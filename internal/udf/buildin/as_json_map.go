package buildin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/viant/toolbox/data"
)

// AsJSONMap decodes one JSON object without treating arrays as key-value pairs.
func AsJSONMap(source interface{}, _ data.Map) (interface{}, error) {
	var reader io.Reader
	switch value := source.(type) {
	case []byte:
		reader = bytes.NewReader(value)
	case string:
		reader = strings.NewReader(value)
	default:
		return nil, fmt.Errorf("AsJSONMap requires JSON text or bytes, got %T", source)
	}

	decoder := json.NewDecoder(reader)
	decoder.UseNumber()
	var object map[string]interface{}
	if err := decoder.Decode(&object); err != nil {
		return nil, fmt.Errorf("AsJSONMap decode object: %w", err)
	}
	if object == nil {
		return nil, fmt.Errorf("AsJSONMap requires a JSON object")
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return nil, fmt.Errorf("AsJSONMap trailing data: %w", err)
		}
		return nil, fmt.Errorf("AsJSONMap requires exactly one JSON object")
	}
	return nativeJSONValue(object)
}

// Workflow expansion treats json.Number as text. Convert numbers in the
// freshly decoded tree before exposing them to the workflow's state.
func nativeJSONValue(value interface{}) (interface{}, error) {
	switch v := value.(type) {
	case json.Number:
		if strings.ContainsAny(v.String(), ".eE") {
			return v.Float64()
		}
		if integer, err := v.Int64(); err == nil {
			return integer, nil
		}
		return strconv.ParseUint(v.String(), 10, 64)
	case map[string]interface{}:
		for key, item := range v {
			converted, err := nativeJSONValue(item)
			if err != nil {
				return nil, err
			}
			v[key] = converted
		}
	case []interface{}:
		for i, item := range v {
			converted, err := nativeJSONValue(item)
			if err != nil {
				return nil, err
			}
			v[i] = converted
		}
	}
	return value, nil
}
