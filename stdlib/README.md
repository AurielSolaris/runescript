# stdlib

Standard library packages are available through `use "std:<name>";`.
Most packages have implementations in the Go VM and JavaScript. NASM implements
a [subset](../docs/guide/26-native-compilation.md#supported-language-features).

Browser modules use the optional JavaScript target. See
[`rune:dom`](../docs/guide/15-web-pages.md),
[`rune:events`](../docs/guide/28-browser-events.md), [`rune:scheduler`](../docs/guide/41-scheduling.md) and
[`rune:router`](../docs/guide/37-routing.md) for their APIs.

| Package | Status | Source |
|---|---|---|
| [`std:html`](../docs/guide/44-markdown-url.md) | VM and JavaScript | [HTML text and attribute escaping](html/) |
| [`std:markdown`](../docs/guide/44-markdown-url.md) | VM and build time | [Markdown parser and renderers](markdown/) |
| [`std:url`](../docs/guide/44-markdown-url.md) | VM and JavaScript | [URL components and encoding](url/) |
| [`std:string`](../docs/guide/10-std-string.md) | VM and JavaScript, with a NASM subset | [`string.go`](string.go): UTF-8 byte offsets and camelCase names. [`string_objects.go`](string_objects.go): cut, builders, and replacers |
| `std:math` | 2026-10-17 | [`math.go`](math.go): Go's `math`, bit-identical on both targets (`internal/fmath`) |
| `std:io` | 2026-10-17 | [`io.go`](io.go): `print`, `error`, `warn`, standard input; [`utf8.go`](utf8.go) decodes input the WHATWG way |
| [`std:time`](../docs/guide/27-std-time.md) | 2026-12-14 | [`time.go`](time.go) provides timestamps, elapsed time and sleep |
| [`std:boards`](../docs/guide/54-boards-gpio.md) | Go VM registry queries and board builds | [`boards.go`](boards.go) |
| [`std:gpio`](../docs/guide/54-boards-gpio.md) | RP2040 and RP2350 board builds | [`boards.go`](boards.go) and [Pico GPIO](../internal/boardgen/rp2/gpio.h) |
| [`std:uart`, `std:spi`, `std:i2c`, `std:pwm`, `std:interrupts`](../docs/guide/55-board-peripherals.md) | RP2040 and RP2350 board builds | [`peripherals.go`](peripherals.go) |
| `std:process` | 2026-10-17 | [`process.go`](process.go): arguments, environment, working directory, platform |
| `std:fs` | 2026-10-17 | [`fs.go`](fs.go): files and directories, with the same error messages on both targets |
| `std:path` | 2026-10-17 | [`path.go`](path.go): Node.js's `path` semantics, tested against Node.js |
| `std:json` | 2026-10-20 | [`json.go`](json.go): the opaque `json.Value`; one parser on both targets |
| `std:csv` | 2026-10-26 | [`csv.go`](csv.go): RFC 4180, as `Array<Array<string>>` |
| `std:matrix` | 2026-10-26 | [`matrix.go`](matrix.go): checked binary32 and binary64 matrix operations |
| `std:simd` | Go VM, JavaScript and Linux NASM | [`simd.go`](simd.go): checked floating-point lane operations and scalar or packed native arithmetic |
| `std:semver` | 2026-10-26 | [`semver.go`](semver.go): SemVer 2.0.0 with npm's ranges, tested against npm's semver package |
| [`std:http`](../docs/guide/49-std-http.md) | Go VM | Buffered HTTP in [`http.go`](http.go) and streaming in [`http_stream.go`](http_stream.go) |
| [`std:env`](../docs/guide/20-files-and-input.md#environment-variables) | Go VM | [`environment.go`](environment.go): read, list, and modify process environment variables |
| [`std:crypto`](../docs/guide/50-std-crypto.md) | Go VM and Linux NASM | [Go bindings](crypto.go) and [OpenSSL bindings](../libc/linux/crypto.h) |
| [`std:socket`](../docs/guide/51-std-socket.md) | Linux Go VM | [`socket_linux.go`](socket_linux.go): Unix stream sockets, readiness waits, and peer credentials |
| [`rune:unix`](../docs/guide/52-rune-unix.md) | Linux Go VM | [`unix_linux.go`](unix_linux.go), [processes](unix_process_linux.go), [terminals](unix_pty_linux.go), and [rooted files](unix_file_linux.go) |

Functions that reach outside the program (`std:io`, `std:process`,
`std:fs`, `std:path`) take an [`Env`](env.go): the program's streams,
arguments, and platform. Most packages have a JavaScript twin in
[`internal/jsgen/runtime.js`](../internal/jsgen/runtime.js), and the tests
run both on the same programs.

User documentation: [`std:string`](../docs/guide/10-std-string.md),
[`std:math`](../docs/guide/18-numbers.md),
[files, input, and output](../docs/guide/20-files-and-input.md),
[`std:json`](../docs/guide/21-json.md), and
[`std:csv`, `std:matrix`, and `std:semver`](../docs/guide/22-csv-matrix-semver.md).

The host-neutral JavaScript modules for extern functions (`rune:fs`) are
not part of the standard library: they run only on the JavaScript target,
and live in [`internal/jshost`](../internal/jshost/jshost.go) (guide
[chapter 11](../docs/guide/11-javascript.md#host-neutral-modules)).

## std:time

```rsc
use "std:time";

protected int main() {
    float64 start = time.now();
    time.sleep(25);
    trace(time.last(start));
    return 0;
}
```

| Call | Result |
|---|---|
| `time.now()` | `float64` Unix seconds |
| `time.nowNanoSec()` | `int64` Unix nanoseconds |
| `time.nowMilliSec()` | `int64` Unix milliseconds |
| `time.last(start)` | `float64` seconds elapsed since a `time.now()` reading |
| `time.sleep(ms)` | Blocks for an `int` number of milliseconds. Nonpositive values return immediately. |

The clock starts from Unix time and advances monotonically within the runtime.
Later wall-clock corrections do not change elapsed times. Subtract two integer
nanosecond readings for short intervals. Clock resolution depends on the host.
JavaScript sleep requires a host that permits blocking Atomics.wait and supports
SharedArrayBuffer, such as Node or Bun. Browser main threads prohibit blocking waits.
