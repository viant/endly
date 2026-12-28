package exec

import (
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/viant/endly"
	"github.com/viant/toolbox/data"
)

func TestAsyncExecIsolatesInheritedSystemInfo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell")
	}
	parent := endly.New().NewContext(nil)
	t.Cleanup(parent.Close)
	service := New()
	require.NoError(t, service.Run(parent, NewRunRequest(nil, false, "true")).Err)
	osInfo := data.Map{"user": "parent", "custom": "keep"}
	parent.State()["os"] = osInfo
	first, second := parent.Clone(), parent.Clone()
	first.MakeAsyncSafe()
	second.MakeAsyncSafe()
	require.NoError(t, service.Run(first, NewRunRequest(nil, false, "true")).Err)
	require.Equal(t, "parent", osInfo["user"])
	require.Equal(t, "parent", second.Expand("$os.user"))
	require.NotEqual(t, "parent", first.Expand("$os.user"))
	require.Equal(t, "keep", first.Expand("$os.custom"))

	var group sync.WaitGroup
	for _, child := range []*endly.Context{first, second} {
		group.Go(func() {
			if err := service.Run(child, NewRunRequest(nil, false, "true", "true")).Err; err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	require.Equal(t, data.Map{"user": "parent", "custom": "keep"}, osInfo)
}
