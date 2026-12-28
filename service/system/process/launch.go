package process

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/viant/endly"
)

// LaunchRequest starts a local executable without a shell. All files are
// relative to Directory. A ready file must be created by this launch.
type LaunchRequest struct {
	Command      string
	Arguments    []string
	Directory    string
	OutputFile   string
	ReadyFile    string
	ReadyPattern string
	TimeoutMs    int
}

type LaunchResponse struct {
	Handle     string
	Pid        int
	ReadyValue string
}

type TerminateRequest struct {
	Handle string
}

type localChildren struct{ sync.Map }

type localChild struct {
	process  *os.Process
	done     chan struct{}
	exitErr  error
	stopOnce sync.Once
	stopErr  error
}

func launch(ctx *endly.Context, r *LaunchRequest) (*LaunchResponse, error) {
	if r.Command == "" || r.TimeoutMs < 0 || (r.ReadyFile == "" && r.ReadyPattern != "") {
		return nil, fmt.Errorf("launch requires a command, nonnegative timeout and a ready file for a pattern")
	}
	if err := ctx.Background().Err(); err != nil {
		return nil, err
	}
	dir := r.Directory
	if dir == "" {
		dir = "."
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var pattern *regexp.Regexp
	if r.ReadyPattern != "" {
		pattern, err = regexp.Compile(r.ReadyPattern)
		if err != nil {
			return nil, err
		}
	}
	if r.ReadyFile != "" {
		if !filepath.IsLocal(r.ReadyFile) || r.ReadyFile == r.OutputFile {
			return nil, fmt.Errorf("ready file must be a separate relative path")
		}
		if _, err := root.Lstat(r.ReadyFile); err == nil {
			return nil, fmt.Errorf("ready file %q already exists", r.ReadyFile)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	cmd := exec.Command(r.Command, r.Arguments...)
	cmd.Dir = dir
	if r.OutputFile != "" {
		out, err := root.OpenFile(r.OutputFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		defer out.Close()
		cmd.Stdout, cmd.Stderr = out, out
	}
	var children *localChildren
	if !ctx.GetInto((*localChildren)(nil), &children) {
		children = &localChildren{}
		if err := ctx.Put((*localChildren)(nil), children); err != nil {
			return nil, err
		}
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	child := &localChild{process: cmd.Process, done: make(chan struct{})}
	go func() {
		child.exitErr = cmd.Wait()
		close(child.done)
	}()
	result := &LaunchResponse{Handle: uuid.NewString(), Pid: cmd.Process.Pid}
	if r.ReadyFile != "" {
		timeout := 10 * time.Second
		if r.TimeoutMs > 0 {
			timeout = time.Duration(r.TimeoutMs) * time.Millisecond
		}
		wait, cancel := context.WithTimeout(ctx.Background(), timeout)
		defer cancel()
		result.ReadyValue, err = child.waitReady(wait, root, r.ReadyFile, pattern)
		if err != nil {
			return nil, errors.Join(err, child.stop())
		}
	}
	children.Store(result.Handle, child)
	ctx.Deffer(func() {
		children.Delete(result.Handle)
		_ = child.stop()
	})
	return result, nil
}

func (p *localChild) waitReady(ctx context.Context, root *os.Root, file string, pattern *regexp.Regexp) (string, error) {
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("waiting for ready file %q: %w", file, ctx.Err())
		case <-p.done:
			if p.exitErr != nil {
				return "", fmt.Errorf("process exited before readiness: %w", p.exitErr)
			}
			return "", fmt.Errorf("process exited before readiness")
		case <-tick.C:
			info, err := root.Lstat(file)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return "", err
			}
			if !info.Mode().IsRegular() {
				return "", fmt.Errorf("ready file must be a regular file")
			}
			if pattern == nil {
				return "", nil
			}
			f, err := root.Open(file)
			if err != nil {
				return "", err
			}
			data, err := io.ReadAll(io.LimitReader(f, 64<<10))
			f.Close()
			if err != nil {
				return "", err
			}
			if match := pattern.FindSubmatch(data); len(match) > 0 {
				if len(match) > 1 {
					return string(match[1]), nil
				}
				return string(match[0]), nil
			}
		}
	}
}

func terminate(ctx *endly.Context, r *TerminateRequest) error {
	var children *localChildren
	if ctx.GetInto((*localChildren)(nil), &children) {
		if value, ok := children.LoadAndDelete(r.Handle); ok {
			return value.(*localChild).stop()
		}
	}
	return fmt.Errorf("unknown local process handle")
}

func (p *localChild) stop() error {
	p.stopOnce.Do(func() {
		select {
		case <-p.done:
			return
		default:
		}
		err := p.process.Signal(syscall.SIGTERM)
		if err == nil || errors.Is(err, os.ErrProcessDone) {
			select {
			case <-p.done:
				return
			case <-time.After(2 * time.Second):
			}
		}
		if err := p.process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			p.stopErr = err
			return
		}
		<-p.done
	})
	return p.stopErr
}
