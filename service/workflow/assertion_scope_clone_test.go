package workflow

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/viant/endly"
	"github.com/viant/endly/model/msg"
	"github.com/viant/toolbox/data"
)

func TestAssertionScopeSharesStateAndKeepsChildLifecycle(t *testing.T) {
	parent := endly.New().NewContext(nil)
	parentEvents := 0
	parent.SetListener(func(msg.Event) { parentEvents++ })
	scope := newWorkflowAssertionScope(parent)
	child := scope.context
	require.NotSame(t, parent, child)
	require.Same(t, parent.Wait, child.Wait)

	child.State()["fromChild"] = 1
	require.Equal(t, 1, parent.State()["fromChild"])
	parent.State()["fromParent"] = 2
	require.Equal(t, 2, child.State()["fromParent"])
	ordinary := parent.Clone()
	ordinary.State()["fromChild"] = 3
	require.Equal(t, 1, child.State()["fromChild"])

	childEvents := 0
	child.SetListener(func(msg.Event) { childEvents++ })
	child.Publish("child")
	parent.Publish("parent")
	require.Equal(t, 1, parentEvents)
	require.Equal(t, 1, childEvents)

	cleanups := 0
	child.Deffer(func() { cleanups++ })
	require.False(t, child.IsClosed())
	require.Zero(t, cleanups)
	parent.Close()
	require.True(t, child.IsClosed())
	require.Equal(t, 1, cleanups)
}

func BenchmarkWorkflowAssertionScope(b *testing.B) {
	manager := endly.New()
	for _, size := range []int{0, 4096} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			state := data.NewMap()
			for i := range size {
				state[strconv.Itoa(i)] = i
			}
			b.ReportAllocs()
			for b.Loop() {
				parent := manager.NewContext(nil)
				parent.SetState(state)
				newWorkflowAssertionScope(parent)
				parent.Close()
			}
		})
	}
}
