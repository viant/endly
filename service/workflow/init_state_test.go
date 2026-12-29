package workflow

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/viant/endly"
	"github.com/viant/endly/model"
	"github.com/viant/endly/model/msg"
)

func TestOmitInitStateIsScopedToRun(t *testing.T) {
	_, ctx := runtimeURLFixture(t)
	source := filepath.Join(t.TempDir(), "read.yaml")
	require.NoError(t, os.WriteFile(source, []byte(`pipeline:
  read:
    action: nop
    init: {result: '$fixture.value'}
`), 0600))
	var events []*InitEvent
	ctx.Listener = func(event msg.Event) {
		if init, ok := event.Value().(*InitEvent); ok {
			events = append(events, init)
		}
	}
	fixture := map[string]any{"value": "live"}
	ctx.State()["fixture"] = fixture
	for i, omit := range []bool{false, true, false} {
		delete(ctx.State(), "result")
		req := &RunRequest{URL: source, Tasks: "read", SharedState: true, OmitInitState: omit}
		var result RunResponse
		require.NoError(t, endly.Run(ctx, req, &result))
		require.Equal(t, "live", ctx.State()["result"])
		require.Len(t, events, i+1)
		require.Equal(t, "read", events[i].Tasks)
		if omit {
			require.Nil(t, events[i].State)
		} else {
			require.Equal(t, fixture, events[i].State["fixture"])
		}
	}
}

func TestOmitInitStateInheritedByAsyncWorkflows(t *testing.T) {
	_, ctx := runtimeURLFixture(t)
	dir := t.TempDir()
	root := filepath.Join(dir, "root.yaml")
	require.NoError(t, os.WriteFile(root, []byte(`pipeline:
  compact:
    action: workflow:run
    URL: jobs.yaml
    omitInitState: true
    failOnAssertion: true
  sibling:
    action: workflow:run
    URL: read.yaml
    params: {label: sibling}
`), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "jobs.yaml"), []byte(`pipeline:
  jobs:
    multiAction: true
    first:
      action: workflow:run
      ':async': true
      URL: read.yaml
      params: {label: first}
    second:
      action: workflow:run
      ':async': true
      URL: read.yaml
      params: {label: second}
`), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "read.yaml"), []byte(`pipeline:
  read:
    action: nop
    init: {observed: '${params.label}-${fixture.value}'}
`), 0600))
	var omitted []bool
	var observed []any
	ctx.State()["fixture"] = map[string]any{"value": "live"}
	ctx.Listener = func(event msg.Event) {
		switch value := event.Value().(type) {
		case *InitEvent:
			omitted = append(omitted, value.State == nil)
		case *model.ModifiedStateEvent:
			if v, ok := value.Modified["observed"]; ok {
				observed = append(observed, v)
			}
		}
	}
	require.NoError(t, runRuntimeURLFixture(ctx, root))
	require.Equal(t, []bool{false, true, true, true, false}, omitted)
	require.Equal(t, []any{"first-live", "second-live", "sibling-live"}, observed)
}
