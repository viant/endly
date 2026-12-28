package workflow

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/viant/endly"
	"github.com/viant/endly/model"
)

type parallelProbeRequest struct{ ID string }

func TestAsyncProcessStacks(t *testing.T) {
	manager := endly.New()
	manager.Register(New())
	probe := endly.NewAbstractService("stack-probe")
	stacks := make(chan *model.Processes, 2)
	probe.Register(&endly.Route{
		Action:           "observe",
		RequestProvider:  func() any { return &parallelProbeRequest{} },
		ResponseProvider: func() any { return &map[string]any{} },
		Handler: func(ctx *endly.Context, _ any) (any, error) {
			stacks <- processes(ctx)
			return map[string]any{}, nil
		},
	})
	manager.Register(probe)
	ctx := manager.NewContext(nil)
	defer ctx.Close()
	parent := processes(ctx)
	source := filepath.Join(t.TempDir(), "parallel.yaml")
	require.NoError(t, os.WriteFile(source, []byte(`pipeline:
  jobs:
    multiAction: true
    first:
      action: stack-probe:observe
      ':async': true
    second:
      action: stack-probe:observe
      ':async': true
`), 0600))
	require.NoError(t, runRuntimeURLFixture(ctx, source))
	require.Len(t, stacks, 2)
	first, second := <-stacks, <-stacks
	require.NotSame(t, first, second)
	require.NotSame(t, parent, first)
	require.NotSame(t, parent, second)
	require.Nil(t, parent.Last())
}

func TestAsyncLimitAndJoin(t *testing.T) {
	for _, tc := range []struct {
		limit string
		peak  int32
	}{{"2", 2}, {"1", 1}, {"", 3}, {"0", 0}, {"invalid", 0}} {
		t.Run("limit_"+tc.limit, func(t *testing.T) {
			manager := endly.New()
			manager.Register(New())
			fixture := endly.NewAbstractService("parallel-probe")
			var started, active, peak, completed atomic.Int32
			ready := make(chan struct{})
			fixture.Register(&endly.Route{Action: "step", RequestProvider: func() any { return &parallelProbeRequest{} }, ResponseProvider: func() any { return &map[string]any{} }, Handler: func(ctx *endly.Context, input any) (any, error) {
				name := input.(*parallelProbeRequest).ID
				current := active.Add(1)
				defer active.Add(-1)
				defer completed.Add(1)
				for prev := peak.Load(); prev < current; prev = peak.Load() {
					if peak.CompareAndSwap(prev, current) {
						break
					}
				}
				if started.Add(1) == tc.peak {
					close(ready)
				}
				select {
				case <-ready:
				case <-time.After(3 * time.Second):
					return nil, fmt.Errorf("expected concurrency was not reached")
				}
				if name != "b" {
					return nil, fmt.Errorf("failure-%s", name)
				}
				return map[string]any{"result": "ok"}, nil
			}})
			manager.Register(fixture)
			ctx := manager.NewContext(nil)
			defer ctx.Close()
			source := filepath.Join(t.TempDir(), "parallel.yaml")
			task := "pipeline:\n  batch:\n    multiAction: true\n"
			if tc.limit != "" {
				task += "    asyncLimit: $limit\n"
				ctx.State()["limit"] = tc.limit
			}
			for _, name := range []string{"a", "b", "c"} {
				task += fmt.Sprintf("    %s:\n      action: parallel-probe:step\n      ':async': true\n      id: %s\n", name, name)
			}
			require.NoError(t, os.WriteFile(source, []byte(task), 0600))
			err := runRuntimeURLFixture(ctx, source)
			if tc.peak == 0 {
				require.ErrorContains(t, err, "asyncLimit")
				require.Zero(t, started.Load())
				return
			}
			require.Equal(t, int32(3), completed.Load(), "%v", err)
			require.Equal(t, tc.peak, peak.Load())
			require.ErrorContains(t, err, "failure-a")
			require.ErrorContains(t, err, "failure-c")
		})
	}
}
