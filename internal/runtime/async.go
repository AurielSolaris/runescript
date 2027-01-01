package runtime

import (
	"container/heap"
	"time"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

type asyncTask struct {
	when     time.Time
	order    uint64
	callback Value
	site     ir.Span
	running  bool
	done     bool
	observed bool
	failure  *ErrorValue
}

type asyncQueue []*asyncTask

func (q asyncQueue) Len() int { return len(q) }

func (q asyncQueue) Less(i, j int) bool {
	if q[i].when.Equal(q[j].when) {
		return q[i].order < q[j].order
	}
	return q[i].when.Before(q[j].when)
}

func (q asyncQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }

func (q *asyncQueue) Push(x any) { *q = append(*q, x.(*asyncTask)) }

func (q *asyncQueue) Pop() any {
	last := len(*q) - 1
	task := (*q)[last]
	(*q)[last] = nil
	*q = (*q)[:last]
	return task
}

func (in *interp) asyncNative(e *ir.CallNative, args []Value) Value {
	switch e.Func.Name {
	case "spawn":
		return in.scheduleTask(0, args[0], e.Site)
	case "after":
		ms := in.requireValue(args[0], e.Site).Int
		if ms < 0 {
			in.raise(types.RangeErrorT, diagnostics.RunNativeFailed, e.Site, e.Pkg+".after: delay must be nonnegative")
		}
		return in.scheduleTask(time.Duration(ms)*time.Millisecond, args[1], e.Site)
	case "await":
		task := in.requireValue(args[0], e.Site).Opq.(*asyncTask)
		if task.running {
			in.raise(types.ArgumentErrorT, diagnostics.RunNativeFailed, e.Site, e.Pkg+".await: task is already running")
		}
		for !task.done {
			in.runNextTask()
		}
		if task.failure != nil {
			task.observed = true
			in.throw(task.failure)
		}
		return Value{Kind: types.Void}
	default:
		ice("unknown std:async function %s", e.Func.Name)
		return Value{}
	}
}

func (in *interp) scheduleTask(delay time.Duration, callback Value, site ir.Span) Value {
	task := &asyncTask{
		when: time.Now().Add(delay), order: in.asyncOrder,
		callback: in.requireValue(callback, site), site: site,
	}
	in.asyncOrder++
	heap.Push(&in.asyncPending, task)
	return Value{Kind: types.Opaque, Opq: task}
}

// Only the timer waits outside the interpreter. Callbacks run on the VM's
// thread, sharing its environment and mutable RuneScript values.
func (in *interp) runNextTask() {
	task := heap.Pop(&in.asyncPending).(*asyncTask)
	if delay := time.Until(task.when); delay > 0 {
		<-time.After(delay)
	}
	task.running = true
	depth, olds, raising := in.depth, len(in.olds), in.raising
	in.raising = nil
	defer func() {
		task.running, task.done = false, true
		task.callback = Value{}
		if r := recover(); r != nil {
			failure, ok := r.(thrown)
			if !ok {
				panic(r)
			}
			in.releaseCalls(depth)
			in.olds = in.olds[:olds]
			task.failure = failure.err
			in.asyncFailures = append(in.asyncFailures, task)
		}
		in.raising = raising
	}()
	in.callValue(task.callback, nil, task.site)
}

func (in *interp) finishTasks() {
	for len(in.asyncPending) > 0 {
		in.runNextTask()
	}
	for _, task := range in.asyncFailures {
		if !task.observed {
			in.throw(task.failure)
		}
	}
}
