package hoststdlib;

use "std:http";
use "std:process";
use "std:string";
use "./measure.rsc";

private class Input {
    public static string url = "";
    public static Array<Array<string>> headers = [["Content-Type", "application/octet-stream"]];
    public static Array<uint8> data = [];
}

private int() workload(string name, int size, string url) {
    Input.url = url;
    if (name == "http-get-text") {
        return () => {
            http.Response response = http.get(Input.url);
            return http.status(response) + string.len(http.text(response));
        };
    }
    if (name == "http-get-bytes") {
        return () => {
            http.Response response = http.get(Input.url);
            return http.status(response) + score(http.body(response));
        };
    }

    Input.data = string.bytes(string.repeat("a", size));
    if (name == "http-post-bytes") {
        return () => {
            http.Response response = http.request("POST", Input.url, Input.headers, Input.data);
            return http.status(response) + score(http.body(response));
        };
    }
    throw new ArgumentError("unknown workload");
}

protected int main() {
    Array<string> args = process.args();
    measure(workload(args[0], (int) args[1], args[5]), args);
    return 0;
}
