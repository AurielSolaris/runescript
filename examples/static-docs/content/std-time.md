---
section: "Guide"
title: "Measuring time with std:time"
summary: "timestamps, elapsed time, and sleep."
order: 27
source: "docs/guide/27-std-time.md"
description: "Measuring time with std:time — timestamps, elapsed time, and sleep."
---

Import `std:time` to read a timestamp, time a function or pause execution.
For elapsed seconds, save the result of `time.now()` and pass it to
`time.last()` in the same program.

```runescript
package example;

use "std:time";

protected int main() {
    float64 start = time.now();
    time.sleep(25);
    trace("Elapsed seconds", time.last(start));
    return 0;
}
```

The result will usually be close to 0.025 seconds. The scheduler can
delay the program after the requested sleep ends.

## Functions and units

| Call | Return type | Meaning |
|---|---|---|
| `time.now()` | `float64` | Seconds since the Unix epoch, including a fractional part |
| `time.nowMilliSec()` | `int64` | Whole milliseconds since the Unix epoch |
| `time.nowNanoSec()` | `int64` | Nanoseconds since the Unix epoch |
| `time.last(float64 start)` | `float64` | Current seconds minus `start`, which should come from `time.now()` |
| `time.sleep(int ms)` | `void` | Blocks the current thread for the requested milliseconds. Zero and negative values return immediately. |

The Unix epoch is 1970-01-01 00:00:00 UTC. RuneScript anchors its clock
to Unix time, then advances it with a monotonic clock. This keeps elapsed
measurements stable if the system clock changes. A long-running program
can therefore differ from a newly corrected wall clock.

## Time a function in milliseconds

For short intervals, subtract integer nanosecond readings before converting
to `float64`. This preserves differences that can disappear when converting
large timestamps to floating-point seconds. Divide the difference by
1,000,000 to get milliseconds.

```runescript
package example;

use "std:time";

private int fibonacci(int n) {
    if (n < 2) { return n; }
    return fibonacci(n - 1) + fibonacci(n - 2);
}

protected int main() {
    int64 start = time.nowNanoSec();
    int result = fibonacci(15);
    int64 elapsed = time.nowNanoSec() - start;
    float64 ms = (float64) elapsed / 1000000.0;
    trace("Result", result, "milliseconds", ms);
    return 0;
}
```

The result is 610. Timing ends before conversion and printing. For repeatable
comparisons, warm up the function first and record multiple complete calls.
The [Fibonacci runner](https://github.com/AurielSolaris/runescript/blob/main/bench/fibonacci/main.rsc) shows how to accumulate
a time budget and report the mean per call.

## Runtime differences

- The Go VM uses Go's monotonic clock. Native Linux executables use
  `CLOCK_MONOTONIC`. JavaScript uses `performance.now()` and `performance.timeOrigin`.
- Nanoseconds describe the unit. Actual clock resolution depends on the host,
  and two consecutive calls can return the same value.
- In JavaScript, positive sleeps require `SharedArrayBuffer` and blocking
  `Atomics.wait`. Node and Bun support this. Browser main threads prohibit
  blocking waits. A synchronous sleep also pauses the event loop on that thread.
