package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"unicode/utf8"

	"github.com/viant/endly/internal/util"
	"github.com/viant/toolbox/bridge"
)

// Read exactly one envelope. Keep numbers exact, including numbers inside
// params. An ID placeholder distinguishes calls from ID-less notifications.
type rpcEnvelope struct {
	fields map[string]any
	id     json.RawMessage
	idEnd  int
}

func decodeRPC(body []byte) (*rpcEnvelope, error) {
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	if token, err := d.Token(); err != nil || token != json.Delim('{') || !utf8.Valid(body) {
		return nil, errors.New("expected a JSON-RPC object")
	}
	msg := &rpcEnvelope{fields: make(map[string]any)}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil, err
		}
		name, ok := key.(string)
		if _, duplicate := msg.fields[name]; !ok || duplicate {
			return nil, errors.New("invalid or duplicate JSON-RPC member")
		}
		var value any
		if name == "id" {
			if err := d.Decode(&msg.id); err != nil {
				return nil, err
			}
			// The decoder has validated the literal. JSON-RPC permits a string,
			// number or explicit null, never a boolean, array or object.
			switch msg.id[0] {
			case 't', 'f', '[', '{':
				return nil, errors.New("invalid JSON-RPC ID")
			}
			msg.idEnd = int(d.InputOffset())
		} else if err := d.Decode(&value); err != nil {
			return nil, err
		}
		msg.fields[name] = value
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') || msg.fields["jsonrpc"] != "2.0" {
		return nil, errors.New("expected JSON-RPC 2.0")
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("unexpected content after JSON-RPC object")
	}
	return msg, nil
}

func (idx *requestIndex) jsonRPCKey(source interface{}) (string, error) {
	var body []byte
	var err error
	switch req := source.(type) {
	case *bridge.HttpRequest:
		body, err = util.FromPayload(req.Body)
	case *http.Request:
		if req.Body == nil {
			return "", errors.New("missing JSON-RPC request body")
		}
		body, err = io.ReadAll(req.Body)
	default:
		return "", fmt.Errorf("unsupported request type %T", source)
	}
	if err != nil {
		return "", err
	}
	msg, err := decodeRPC(body)
	if err != nil {
		return "", err
	}
	method, _ := msg.fields["method"].(string)
	_, result := msg.fields["result"]
	_, failure := msg.fields["error"]
	if method == "" || result || failure {
		return "", errors.New("expected a JSON-RPC request")
	}
	if params, present := msg.fields["params"]; present {
		switch params.(type) {
		case []any, map[string]any:
		default:
			return "", errors.New("expected structured JSON-RPC params")
		}
	}
	idx.id = msg.id
	key, err := json.Marshal(msg.fields)
	return string(key), err
}

// Prepare immutable slices once per recorded response. Replay replaces only
// the top-level ID and preserves all other result and error bytes.
type rpcResponse struct {
	before, after []byte
}

func prepareRPCResponse(payload string, call bool) (rpcResponse, error) {
	body, err := util.FromPayload(payload)
	if err != nil {
		return rpcResponse{}, err
	}
	if !call {
		if len(body) != 0 {
			return rpcResponse{}, errors.New("a notification must have an empty response")
		}
		return rpcResponse{}, nil
	}
	msg, err := decodeRPC(body)
	if err != nil {
		return rpcResponse{}, err
	}
	_, result := msg.fields["result"]
	_, failure := msg.fields["error"]
	_, method := msg.fields["method"]
	if msg.id == nil || method || result == failure {
		return rpcResponse{}, errors.New("expected a response ID and either result or error")
	}
	return rpcResponse{before: body[:msg.idEnd-len(msg.id)], after: body[msg.idEnd:]}, nil
}

func (r rpcResponse) bind(id []byte) []byte {
	body := make([]byte, 0, len(r.before)+len(id)+len(r.after))
	body = append(body, r.before...)
	body = append(body, id...)
	return append(body, r.after...)
}
