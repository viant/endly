package buildin

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/viant/toolbox/data"
)

func TestAsJSONMap(t *testing.T) {
	const raw = `{"items":[{"Key":"k","Value":[]},{"Key":"n","Value":null}],"numbers":[0,-1,1.25,9007199254740993,18446744073709551615],"text":"$literal"}`
	for _, source := range []interface{}{raw, []byte(raw + "\n")} {
		value, err := AsJSONMap(source, nil)
		require.NoError(t, err)
		state := data.NewMap()
		encoded, err := json.Marshal(state.Expand(value))
		require.NoError(t, err)
		require.Equal(t, raw, string(encoded))
	}
}

func TestAsJSONMapRejectsInvalidInput(t *testing.T) {
	for _, source := range []interface{}{nil, 1, "", "null", "[]", "name: value", `{"a":}`, "{} {}", "{} trailing", `{"id":18446744073709551616}`} {
		value, err := AsJSONMap(source, nil)
		require.Error(t, err)
		require.Nil(t, value)
	}
}
