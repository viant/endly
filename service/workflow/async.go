package workflow

import (
	"errors"
	"fmt"
	"sync"

	"github.com/viant/endly"
	"github.com/viant/endly/model"
	"github.com/viant/endly/model/msg"
)

// Prepare child contexts on the calling goroutine. Each child owns its
// activity stack, index, event buffer and error slot. The caller can keep
// running synchronous actions until the task's join point.
func (s *Service) runAsyncActions(parent *endly.Context, process *model.Process, actions []*model.Action, limit int) func() error {
	type job struct {
		ctx     *endly.Context
		process *model.Process
		action  *model.Action
		events  *msg.Events
	}
	jobs := make([]job, len(actions))
	errs := make([]error, len(actions))
	queue := make(chan int, len(actions))
	for i, action := range actions {
		parent.Publish(NewAsyncEvent(action))
		ctx := parent.Clone()
		events := ctx.MakeAsyncSafe()
		child := model.NewProcess(process.Source, process.Workflow, process)
		child.State = process.State.Clone()
		child.SetTask(process.Task)
		child.TaskNode = process.TaskNode
		ctx.State()[selfStateKey] = child.State
		// Clone inherits the parent's stack. Put rejects an existing key,
		// so remove it before Push initializes a stack local to this job.
		ctx.Context.Remove(processesKey)
		Push(ctx, child)
		jobs[i] = job{ctx, child, action.Clone(), events}
		queue <- i
	}
	close(queue)
	var workers sync.WaitGroup
	for range limit {
		workers.Go(func() {
			for i := range queue {
				j := jobs[i]
				if err := j.ctx.Background().Err(); err != nil {
					errs[i] = err
					continue
				}
				err := j.action.Repeater.Run(j.ctx, "action", s.AbstractService, func() (interface{}, error) {
					return s.runAction(j.ctx, j.action, j.process)
				}, make(map[string]interface{}))
				if err != nil {
					errs[i] = fmt.Errorf("async action %s: %w", j.action.Name, err)
				}
			}
		})
	}
	return func() error {
		workers.Wait()
		// Publish serially in declaration order, after all writes are complete.
		for _, j := range jobs {
			// The cloned context keeps its listener until Close. Release the
			// buffer as soon as its events have been replayed.
			for _, event := range j.events.Drain() {
				parent.Publish(event)
			}
		}
		return errors.Join(errs...)
	}
}
