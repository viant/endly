package workflow

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/viant/endly"
)

func TestWorkflowNestedControlScope(t *testing.T) {
	const source = `pipeline:
  group:
    work:
      action: nop
    catch:
      action: nop
      init: {innerCaught: yes}
    defer:
      action: nop
      init: {innerCleaned: yes}
  failHere:
    action: workflow:fail
    message: outer failure
  catch:
    action: nop
    init: {outerCaught: yes}
  defer:
    action: nop
    init: {outerCleaned: yes}
`
	for _, tc := range []struct{ mode, tasks string }{
		{"legacy", "*"},
		{"path", "*"},
		{"path", "group.work,failHere"},
	} {
		t.Run(tc.mode+"/"+tc.tasks, func(t *testing.T) {
			_, ctx := runtimeURLFixture(t)
			filename := filepath.Join(t.TempDir(), "hooks.yaml")
			require.NoError(t, os.WriteFile(filename, []byte(source), 0600))
			var result RunResponse
			request := &RunRequest{URL: filename, SharedState: true, SelectorMode: tc.mode, Tasks: tc.tasks}
			require.NoError(t, endly.Run(ctx, request, &result))
			require.NotNil(t, ctx.State()["innerCleaned"])
			require.NotNil(t, ctx.State()["outerCleaned"])
			require.NotNil(t, ctx.State()["outerCaught"])
			require.Nil(t, ctx.State()["innerCaught"])
		})
	}
}
