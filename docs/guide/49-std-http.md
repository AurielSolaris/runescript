# HTTP requests with `std:http`

`std:http` provides HTTP and HTTPS on the Go VM and Android APK targets.
`get` and `request` buffer the response before returning. Use `open` for
responses you want to consume in chunks.

Save this program as `fetch.rsc` and run
`runescript run fetch.rsc https://example.org/`.

```actionscript
package fetch;

use "std:http";
use "std:process";

protected int main() {
    Array<string> args = process.args();
    if (args.length == 0) {
        trace("Usage: runescript run fetch.rsc URL");
        return 0;
    }
    http.Response response = http.get(args[0]);
    trace(http.status(response), http.header(response, "content-type"));
    trace(http.text(response));
    return 0;
}
```

| Call | Result |
|---|---|
| `http.get(url)` | Sends a GET to an absolute HTTP or HTTPS URL and returns an `http.Response` |
| `http.request(method, url, headers, body)` | Sends a request with a `string` or `Array<uint8>` body. Pass headers as pairs in an `Array<Array<string>>`, or pass `[]` for no extra headers. |
| `http.status(response)` | Numeric HTTP status code |
| `http.header(response, name)` | First matching header value, or an empty string |
| `http.headerValues(response, name)` | All matching values, or an empty array |
| `http.body(response)` | Response body as an `Array<uint8>` |
| `http.text(response)` | Response body decoded as UTF-8, replacing invalid bytes |

Header names are case-insensitive. You can pass multiple pairs with the same
name. Set the content type explicitly when sending JSON or binary data.

```actionscript
http.Response response = http.request(
    "POST", url, [["Content-Type", "application/json"]], "{\"count\":1}");
```

The Go VM uses its default redirect and TLS behavior and a 30-second total
timeout. Buffered requests have a 16 MiB response body limit on both targets. Statuses such as 404 and 500 are
ordinary responses. Invalid requests, transport failures, and oversized bodies
throw catchable errors.

Browser-hosted Go VM builds are subject to the browser's networking rules.
JavaScript and web builds report
[`ASX-TARGET-005`](08-diagnostics.md#use-errors), and NASM does
not implement this package.

## Asynchronous requests in Android apps

`http.start(method, url, headers, body)` accepts a string body and starts a
buffered request on a background thread on Android or a goroutine in the Go
VM. It returns an `http.Pending`. Call `http.poll(pending)` to read the result.
It returns a null response while the request is running, returns the response
once ready, or throws a request error.

From an Android Activity, use `start` and schedule polling with
`android.after`. Android rejects synchronous `get` and `request` calls on the
main thread. The APK builder declares `android.permission.INTERNET` when the
emitted program uses a request. Android uses platform TLS and redirect policy,
with 30-second connection and read timeouts. Use HTTPS for app requests.

## Streaming responses

`http.open(method, url, headers, body, options)` returns an
`http.StreamResponse` once response headers arrive. The request body can
be a string or `Array<uint8>`. Inspect the status and headers with
`http.status`, `http.header`, and `http.headerValues`.

```actionscript
http.StreamOptions options = http.streamOptions();
http.setTimeouts(options, 10000, 300000);
Array<Array<string>> headers = [];
http.StreamResponse response = http.open("GET", url, headers, "", options);
try {
    trace(http.status(response));
    int64 size = 0;
    Array<uint8> chunk = http.read(response, 65536);
    while (chunk.length != 0) {
        size += (int64) chunk.length;
        chunk = http.read(response, 65536);
    }
    trace(size);
} finally {
    http.close(response);
}
```

| Function | Behavior |
|---|---|
| `http.setTimeouts(options, headersMs, totalMs)` | Sets the response-header and total timeouts in milliseconds. Each defaults to 30 seconds, and zero disables that timeout. The total timeout includes body reads. |
| `http.addRootCA(options, pem)` | Adds PEM certificates to the system trust roots for requests using these options. TLS verification stays enabled. |
| `http.setFollowSameOriginRedirects(options, enabled)` | Opts into following redirects with the same scheme and host including the port. By default, `open` returns redirect responses to the caller. |
| `http.read(response, maxBytes)` | Returns up to the requested number of bytes, with a maximum of 64 KiB per call. It returns an empty array at EOF. Timeouts and interrupted or incomplete responses throw an error. |
| `http.close(response)` | Cancels the request and releases the body early. It is safe to call more than once. The VM also closes outstanding streams at program exit. |

Streams have no 16 MiB body cap and return the bytes without automatic
content decompression. Streaming is available in the non-browser Go VM.
