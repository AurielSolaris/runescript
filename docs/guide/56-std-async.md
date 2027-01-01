# Cooperative tasks with `std:async`

`std:async` supports only the Go VM, Linux native builds for x86 and x86-64,
and standalone Node.js modules. A task runs a callback with the
signature `void()`.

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
task already on the call stack throws an `ArgumentError`. The runtime finishes
pending tasks before exiting and reports failures from tasks whose errors
were never observed through `await`.

For Node.js, build with `runescript build --target js` and run the module
with Node.js 24.2 or newer. Timers leave the Node.js event loop free while
`async.await` waits. If you import the generated module, use
`const exitCode = await run()`. Each module instance supports one active
run at a time. Synchronous library callbacks, such as array sort
comparators, must finish synchronously. [Node.js entry point API](https://nodejs.org/api/esm.html#importmetamain)

Browser and web builds are outside the scope of this JavaScript support.
