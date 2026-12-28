package process

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/viant/endly"
)

// Use the test executable itself so the tests need no shell or installed tools.
func TestLocalLaunchChild(t *testing.T) {
	n := len(os.Args)
	if n < 3 || os.Args[n-2] != "--" {
		return
	}
	if os.Args[n-1] == "exit" {
		os.Exit(3)
	}
	if err := os.WriteFile("ready", []byte("starting"), 0600); err != nil {
		os.Exit(4)
	}
	time.Sleep(50 * time.Millisecond)
	if err := os.WriteFile("ready", []byte(os.Args[n-1]+"\nsecond line"), 0600); err != nil {
		os.Exit(5)
	}
	time.Sleep(15 * time.Second)
}

func launchFixture(t *testing.T) *LaunchRequest {
	t.Helper()
	path, err := os.Executable()
	require.NoError(t, err)
	return &LaunchRequest{Command: path, Arguments: []string{"-test.run=^TestLocalLaunchChild$", "--", "port 4321 ; $literal"}, Directory: t.TempDir(), ReadyFile: "ready", ReadyPattern: "^port ([0-9]+) ; \\$literal\\n", OutputFile: "child.log", TimeoutMs: 4000}
}

func TestLocalLaunchLifecycle(t *testing.T) {
	ctx := endly.New().NewContext(nil)
	defer ctx.Close()
	req := launchFixture(t)
	var first, second LaunchResponse
	require.NoError(t, endly.Run(ctx, req, &first))
	require.Equal(t, "4321", first.ReadyValue)
	require.Positive(t, first.Pid)
	info, err := os.Stat(filepath.Join(req.Directory, req.OutputFile))
	require.NoError(t, err)
	require.Zero(t, info.Mode().Perm()&0077)
	require.NoError(t, endly.Run(ctx, launchFixture(t), &second))
	require.NotEqual(t, first.Pid, second.Pid)
	other := endly.New().NewContext(nil)
	defer other.Close()
	require.Error(t, terminate(other, &TerminateRequest{Handle: first.Handle}))
	var children *localChildren
	require.True(t, ctx.GetInto((*localChildren)(nil), &children))
	a, _ := children.Load(first.Handle)
	b, _ := children.Load(second.Handle)
	require.NoError(t, endly.Run(ctx, &TerminateRequest{Handle: first.Handle}, &StopResponse{}))
	select {
	case <-a.(*localChild).done:
	default:
		t.Fatal("terminate did not reap the child")
	}
	select {
	case <-b.(*localChild).done:
		t.Fatal("sibling was stopped")
	default:
	}
	require.Error(t, terminate(ctx, &TerminateRequest{Handle: first.Handle}))
	ctx.Close()
	select {
	case <-b.(*localChild).done:
	default:
		t.Fatal("context cleanup left a live child")
	}
}

func TestLocalLaunchReadinessErrors(t *testing.T) {
	ctx := endly.New().NewContext(nil)
	defer ctx.Close()
	r := launchFixture(t)
	require.NoError(t, os.WriteFile(filepath.Join(r.Directory, r.ReadyFile), []byte("stale"), 0600))
	_, err := launch(ctx, r)
	require.ErrorContains(t, err, "already exists")
	r.ReadyFile = "../outside"
	_, err = launch(ctx, r)
	require.ErrorContains(t, err, "relative")
	r = launchFixture(t)
	r.Arguments[2] = "exit"
	_, err = launch(ctx, r)
	require.ErrorContains(t, err, "exited before readiness")
	r = launchFixture(t)
	r.TimeoutMs = 150
	r.ReadyPattern = "never"
	_, err = launch(ctx, r)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	r = launchFixture(t)
	cancelled, cancel := context.WithCancel(context.Background())
	ctx.SetBackground(cancelled)
	cancel()
	_, err = launch(ctx, r)
	require.ErrorIs(t, err, context.Canceled)
}

func TestLocalLaunchRejectsInvalidInputs(t *testing.T) {
	ctx := endly.New().NewContext(nil)
	defer ctx.Close()
	for _, req := range []LaunchRequest{
		{}, {Command: "unused", TimeoutMs: -1},
		{Command: "unused", ReadyPattern: "ok"},
		{Command: "unused", ReadyFile: "ready", ReadyPattern: "("},
		{Command: "unused", ReadyFile: "ready", OutputFile: "ready"},
	} {
		_, err := launch(ctx, &req)
		require.Error(t, err)
	}
	r := launchFixture(t)
	log := filepath.Join(r.Directory, r.OutputFile)
	require.NoError(t, os.WriteFile(log, []byte("existing"), 0600))
	_, err := launch(ctx, r)
	require.ErrorIs(t, err, os.ErrExist)
	data, err := os.ReadFile(log)
	require.NoError(t, err)
	require.Equal(t, "existing", string(data))
}
