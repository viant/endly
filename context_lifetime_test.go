package endly_test

import (
	"runtime"
	"testing"
	"weak"

	"github.com/stretchr/testify/require"
	"github.com/viant/endly"
)

// Keep the root open while the completed workflow's fixture goes out of scope.
func makeFixture(parent *endly.Context, closeFn func()) weak.Pointer[[65536]byte] {
	child := parent.Clone()
	fixture := new([65536]byte)
	child.State()["fixture"] = fixture
	child.Deffer(closeFn)
	return weak.Make(fixture)
}

func TestContextCloneReleasesStateBeforeSessionClose(t *testing.T) {
	parent := endly.New().NewContext(nil)
	calls := 0
	ref := makeFixture(parent, func() { calls++ })
	for range 5 {
		runtime.GC()
		if ref.Value() == nil {
			break
		}
	}
	require.True(t, ref.Value() == nil, "child state still retained by parent")
	require.Zero(t, calls)
	parent.Close()
	require.Equal(t, 1, calls)
}

func TestContextCloneCleanupOrderAndIsolation(t *testing.T) {
	root := endly.New().NewContext(nil)
	var order []string
	root.Deffer(func() { order = append(order, "root") })
	job := root.Clone()
	job.MakeAsyncSafe()
	nested := job.Clone()
	nested.Deffer(func() { order = append(order, "nested") })
	job.Deffer(func() { order = append(order, "job") })
	root.Close()
	require.True(t, job.IsClosed())
	require.True(t, nested.IsClosed())
	require.Equal(t, []string{"nested", "job", "root"}, order)
}
