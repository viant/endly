package dsunit

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/viant/dsc"
	"github.com/viant/dsunit"
	dsurl "github.com/viant/dsunit/url"
	"github.com/viant/endly"
	"github.com/viant/toolbox"
)

func TestJSONFixtureNumberTypes(t *testing.T) {
	const first = `{"events":-9007199254740993,"values":[9223372036854775807,18446744073709551615,null,0.5]}`
	const second = `{"events":-9223372036854775808,"values":[9007199254740993]}`
	for _, content := range []string{"[" + first + "," + second + "]", first + "\n" + second} {
		records, err := decodeJSONFixture([]byte(content))
		require.NoError(t, err)
		require.Equal(t, []map[string]interface{}{
			{"events": int64(-9007199254740993), "values": []interface{}{int64(math.MaxInt64), uint64(math.MaxUint64), nil, 0.5}},
			{"events": int64(math.MinInt64), "values": []interface{}{int64(9007199254740993)}},
		}, records)
	}
	_, err := decodeJSONFixture([]byte(`[{"events":9007199254740993}] {}`))
	require.Error(t, err)
	_, err = decodeJSONFixture([]byte(" \n "))
	require.Error(t, err)
}

func TestDSUnitPrepareKeepsInt64Fixtures(t *testing.T) {
	dir := t.TempDir()
	fixture := filepath.Join(dir, "events.json")
	schema := filepath.Join(dir, "schema.sql")
	require.NoError(t, os.WriteFile(fixture, []byte(`[{},{"mask":-9007199254740993,"stamp":"$fixtureTime"},{"mask":9223372036854775807,"stamp":"$fixtureTime"}]`), 0600))
	require.NoError(t, os.WriteFile(schema, []byte("CREATE TABLE events (mask BIGINT, stamp TEXT);"), 0600))

	ctx := endly.New().NewContext(toolbox.NewContext())
	state := ctx.State()
	state.Put("fixtureTime", "2026-01-02 03:04:05")
	svc := New().(*service)
	cfg := dsc.NewConfig("sqlite", filepath.Join(dir, "fixtures.db"), "")
	response := svc.Run(ctx, dsunit.NewInitRequest("fixtures", false, dsunit.NewRegisterRequest("fixtures", cfg),
		nil, nil, dsunit.NewRunScriptRequest("fixtures", dsurl.NewResource(schema))))
	require.Empty(t, response.Error)

	request := dsunit.NewPrepareRequest(dsunit.NewDatasetResource("fixtures", fixture, "", ""))
	request.Expand = true
	for range 2 {
		response = svc.Run(ctx, request)
		require.Empty(t, response.Error)
	}
	type event struct {
		Mask  int64
		Stamp string
	}
	var events []event
	require.NoError(t, svc.Service.Registry().Get("fixtures").ReadAll(&events, "SELECT mask, stamp FROM events ORDER BY mask", nil, nil))
	require.Equal(t, []event{
		{Mask: -9007199254740993, Stamp: "2026-01-02 03:04:05"},
		{Mask: math.MaxInt64, Stamp: "2026-01-02 03:04:05"},
	}, events)
}
