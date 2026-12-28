package workflow

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/viant/endly"
)

func TestMinEndlyVersion(t *testing.T) {
	for _, test := range []struct {
		required, current, wantError string
	}{
		{"", "dev", ""},
		{"v0.96.2", "0.96.2\n", ""},
		{"0.9.9", "v0.10.0", ""},
		{"1.2.3", "1.2.3+local", ""},
		{"1.2.3", "1.2.3-rc.1", "running v1.2.3-rc.1"},
		{"1.2.3-rc.10", "1.2.3-rc.2", "requires Endly"},
		{"0.10.0", "0.9.99", "requires Endly"},
		{"1.0.0", "dev", "cannot verify"},
		{"latest", "1.0.0", "invalid minEndlyVersion"},
		{">=1.0.0", "1.2.0", "invalid minEndlyVersion"},
	} {
		err := checkMinEndlyVersion(test.required, test.current)
		if test.wantError == "" {
			require.NoError(t, err)
		} else {
			require.ErrorContains(t, err, test.wantError)
		}
	}
}

func TestMinEndlyVersionEntryOnly(t *testing.T) {
	_, ctx := runtimeURLFixture(t)
	dir := t.TempDir()
	child := filepath.Join(dir, "child.yaml")
	parent := filepath.Join(dir, "run.yaml")
	require.NoError(t, os.WriteFile(child, []byte(`minEndlyVersion: "9999.0.0"
init:
  invoked: true
pipeline:
  check:
    action: nop
`), 0600))
	err := runRuntimeURLFixture(ctx, child)
	require.ErrorContains(t, err, "9999.0.0")
	require.ErrorContains(t, err, endly.GetVersion())
	require.NotContains(t, ctx.State(), "invoked")

	require.NoError(t, os.WriteFile(parent, []byte(`minEndlyVersion: "0.1.0"
pipeline:
  child:
    action: workflow:run
    sharedState: true
    URL: `+child+"\n"), 0600))
	require.NoError(t, runRuntimeURLFixture(ctx, parent))
	require.Equal(t, true, ctx.State()["invoked"])
}
