package main;

use "rune:android";
use "std:http";
use "std:string";

private class Probe {
    public static http.Pending request;
    public static http.Pending invalid;
}

private void checkInvalid() {
    try {
        http.Response response = http.poll(Probe.invalid);
        if (!response.isNull) { throw new Error("expected a malformed URL error"); }
        android.Task next = android.after(100, checkInvalid);
        if (next.isNull) { throw new Error("polling could not be scheduled"); }
    } catch (Error error) {
        if (!string.contains(error.message, "http: ")) {
            android.log("RUNESCRIPT_ANDROID_HTTPS_ERROR " + error.message);
            return;
        }
        android.log("RUNESCRIPT_ANDROID_HTTPS_INVALID_OK");
    }
}

private void check() {
    try {
        http.Response response = http.poll(Probe.request);
        if (response.isNull) {
            android.Task next = android.after(100, check);
            if (next.isNull) { throw new Error("polling could not be scheduled"); }
            return;
        }
        if (http.status(response) != 200 || !string.contains(http.text(response), "Example Domain") ||
            http.body(response).length == 0 || http.headerValues(response, "content-type").length == 0 ||
            http.header(response, "Content-Type") == "") {
            throw new Error("HTTPS response status, headers, or body mismatch");
        }
        android.log("RUNESCRIPT_ANDROID_HTTPS_OK");
    } catch (Error error) {
        android.log("RUNESCRIPT_ANDROID_HTTPS_ERROR " + error.message);
    }
}

protected int main() {
    android.render(android.text("HTTPS fixture"));
    Probe.request = http.start("GET", "https://example.com/", [], "");
    Probe.invalid = http.start("GET", "not a URL", [], "");
    checkInvalid();
    check();
    return 0;
}
