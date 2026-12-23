---
section: "Guide"
title: "HTTP requests with std:http"
summary: "requests, headers, and text and binary responses."
order: 43
source: "docs/guide/49-std-http.md"
description: "HTTP requests with std:http — requests, headers, and text and binary responses."
---

`std:http` wraps Go's [`net/http` client](https://pkg.go.dev/net/http#Client).
The Go VM sends requests synchronously and reads the response before returning.

Save this program as `fetch.rsc` and run
`runescript run fetch.rsc https://example.org/`.

```runescript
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

```runescript
http.Response response = http.request(
    "POST", url, [["Content-Type", "application/json"]], "{\"count\":1}");
```

Requests use Go's default redirect and TLS behavior, with a 30-second total
timeout and a 16 MiB response body limit. Statuses such as 404 and 500 are
ordinary responses. Invalid requests, transport failures, and oversized bodies
throw catchable errors.

Browser-hosted Go VM builds are subject to the browser's networking rules.
Calls require the Go VM. JavaScript and web builds report
[`ASX-TARGET-005`](diagnostics.html#use-errors), and NASM does
not implement this package.
