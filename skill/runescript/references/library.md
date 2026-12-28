# Standard library and host boundaries

Import a library with `use "std:<package>";` and call its qualifier, such as `string.fields(line)`. The standard library function names are RuneScript names, generally camelCase. They are not interchangeable with JavaScript methods or the Go standard library. To use a standard-library call as a callback, wrap it in a lambda.

## Choose an API by data representation

| Need | Use | Check before using |
| --- | --- | --- |
| Text processing | `std:string` | Determine whether an API measures UTF-8 bytes or Unicode scalars. `string.len` reports bytes and `string.runeCount` reports scalars. Slicing/decoding must respect encoding boundaries. For binary data use bytes. |
| Diagnostic or normal text output | `trace(...)`, `io.print`, `io.error` | `trace` prints supported values separated by spaces with a newline. `io.print` takes text without adding a newline. Reserve standard error for CLI failures when output will be parsed. |
| Binary streams | `std:io`, `Array<uint8>` | `io.stream.read(limit)` or `read(reader, limit)` may return short chunks. An empty chunk marks EOF. Open a reader with `io.stream.open(path)`, close it on every path, and write bytes with `io.stream.write(bytes)`. |
| Comparing binary chunks | `io.stream.commonPrefix(a, startA, b, startB, length)`, `io.stream.countByte(a, start, length, byte)` when present in the checkout | Zero-based ranges must fit both inputs. The first result is a matched length, and the second is a count. The bulk path can use packed operations without per-byte RuneScript calls. See `examples/r-utils/r-cmp.rsc` for partial chunks, line counts, and EOF handling. |
| CLI environment | `std:process`, `std:io` | `process.args()` contains values after the source argument. Use fixtures for stdin, argv, output, error output, and nonzero exit codes. |
| Process environment variables | `std:env` | Use `env.has(name)` to distinguish an empty value from a missing variable. `env.set` and `env.unset` change the Go VM process environment and affect children that inherit it. |
| Files and paths | `std:fs`, `std:path` | Select bytes or decoded text intentionally. Use path helpers instead of concatenating separators. Filesystem availability depends on host services and backend coverage. |
| JSON | `std:json` | Convert `json.Value` with `json.get`, `json.at`, `json.items` and checked `json.as*` calls. Use `json.has` for optional members. Copy validated fields into typed structs. Integer readers care about the original JSON number form. |
| CSV and versions | `std:csv`, `std:semver` | Use shaped arrays such as `Array<Array<string>>` for CSV. Use the SemVer API for ordering and ranges. |
| Numerical arrays | `std:matrix`, `std:simd` | Use unsuffixed matrix calls with binary64 arrays and the `32` variants with binary32 arrays. Use `std:simd` for fixed-lane array operations. |
| Timing and math | `std:time`, `std:math` | Use typed numeric signatures. `time.nowNanoSec()` provides an `int64` timestamp for interval measurement. `time.sleep` blocks and is unsuitable for browser main-thread timers. |
| Application UI | `rune:ui`, `rune:ui/desktop` | Use `ui.Node` templates, CSS-like styles, and `ui.renderRGBA`. Use the Linux desktop host for OpenGL presentation and input. [Guide](../../../docs/guide/53-rune-ui.md) |
| HTML, Markdown, URLs | `std:html`, `std:markdown`, `std:url` | Use escape helpers outside templates, and use an explicitly supported HTML result at the rendering boundary. JavaScript Markdown support may require source literals for compile-time rendering. |
| HTTP | `std:http` | `http.get` and `http.request` buffer up to 16 MiB. Use `http.open` in the non-browser Go VM for larger responses or to check status before reading. |
| Local IPC | `std:socket` | On the Linux Go VM, use pathname Unix stream sockets and `socket.wait` to service multiple peers. Check `socket.peer` before authorizing requests. |
| Cryptography | `std:crypto` | Confirm backend support. Native crypto may require the system OpenSSL development package. |
| Linux process and filesystem operations | `rune:unix` | On the Linux Go VM, use `unix.invoke` for synchronous commands, `unix.spawn` and `unix.wait` for supervised children, and `unix.openRoot` for rooted file operations. |

## Binary stream pattern

```rsc
package main;
use "std:io";

protected int main() {
    while (true) {
        Array<uint8> chunk = io.stream.read(4096);
        if (chunk.length == 0) {
            return 0;
        }
        io.stream.write(chunk);
    }
    return 0;
}
```

The final return satisfies the checker, which does not treat the loop itself as proof of termination. Test the program with invalid UTF-8, zero bytes, and more than one chunk when preserving exact bytes is required.

For an HTTP stream, create `http.streamOptions()`, pass it to `http.open`, and check the status before consuming the body. `http.read(response, maxBytes)` may return a short chunk and returns an empty array at EOF. Close the response in `finally` to release it after errors or early exits. Redirects are returned to the caller by default. Set deadlines and add PEM trust roots through the options when the service requires them.
[HTTP guide](../../../docs/guide/49-std-http.md#streaming-responses)

Unix stream sockets carry byte streams. Keep partial reads and writes in per-connection state. Check `socket.wouldBlock(result)` before treating empty `socket.data(result)` as EOF. `socket.close` releases the descriptor, and the program that owns the socket path removes it.
[Socket guide](../../../docs/guide/51-std-socket.md)

Use the canonical `use "rune:unix";` import and the `unix` qualifier. Check
`unix.exitKind` after waits, and remove completed child and PTY interests from
`socket.wait`. Use a stable advisory lock file and sync the replacement file
and destination directory when committing state. Exercise rooted paths with
escaping symlinks, and use `int64` for offsets and timestamp seconds.
[Unix processes and filesystem guide](../../../docs/guide/52-rune-unix.md)

## Locate a signature or availability

- Start at [stdlib index](../../../stdlib/README.md) and the specific registration in `stdlib/*.go`. Inspect the parameter types and result type. Go implementation function names may differ from the exported RuneScript API name.
- For filesystem, process, stream and path details use [files and input](../../../docs/guide/20-files-and-input.md). For text methods use [std:string](../../../docs/guide/10-std-string.md). For data handling see [JSON](../../../docs/guide/21-json.md) and [CSV, matrices and versions](../../../docs/guide/22-csv-matrix-semver.md). For content APIs see [Markdown and URLs](../../../docs/guide/44-markdown-url.md).
- For JavaScript check `internal/jsgen/runtime.js` and the library call handling in `internal/jsgen/expr.go`. Node's CLI adapter supplies host capabilities. A browser module executed through `run(options)` may require explicit file or binary-output adapters. For native, `internal/asmgen/abi/abi.go` lists mapped host calls, with some built-ins handled directly in the emitters. Build the actual usage to check reachability and target limitations.
- Keep imports distinct. `use "rune:dom";` is browser functionality, `use "rune:gfx";` is graphics, and `extern "rune:fs" ...;` is JavaScript host interop. When `std:fs` covers the use case, it avoids an unnecessary extern boundary.

For numerical code, annotate array literals with the intended precision.
For example, use `Array<Array<float32>>` with `matrix.mul32`, and
`Array<float32>` with `simd.dot32`. SIMD accepts 4 or 8 binary32 lanes
and 2 or 4 binary64 lanes. Check shape errors, null elements and
NaN handling across the requested targets. The guide lists which native
operations use packed arithmetic, when CUDA is used, and the error
bounds of `expApprox32` and `expApprox64`.
[Matrix and SIMD guide](../../../docs/guide/22-csv-matrix-semver.md)
