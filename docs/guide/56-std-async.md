# Cooperative tasks with `std:async`

`std:async` is supported only by the Go VM and Linux native builds for
x86 and x86-64. A task runs a callback with the signature `void()`.

```runescript
package app;
use "std:async";

private void greet() {
    trace("hello from a task");
}

protected int main() {
    async.Task greeting = async.after(20, greet);
    trace("scheduled");
    async.await(greeting);
    return 0;
}
```

- `async.spawn(callback)` queues a callback for immediate execution.
- `async.after(milliseconds, callback)` queues a callback with a delay.
  The delay starts when you schedule it. A negative delay throws a
  `RangeError`.
- `async.await(task)` runs queued callbacks as they become ready until
  the given task completes. You can await the same task again. Each
  callback runs once, and `await` rethrows any error from that callback.

Callbacks run one at a time when the program awaits a task or after
`main` returns successfully. Callbacks can await other tasks. Awaiting a
task already on the call stack throws an `ArgumentError`. The VM finishes
pending tasks before exiting and reports failures from tasks whose errors
were never observed through `await`.
