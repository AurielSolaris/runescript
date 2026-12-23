package hoststdlib;

use "std:crypto";
use "std:http";
use "std:process";
use "std:string";
use "std:time";

private int score(Array<uint8> data) {
    return data.length + (int) data[0];
}

private class Input {
    public static int size = 0;
    public static string url = "";
    public static Array<Array<string>> headers = [["Content-Type", "application/octet-stream"]];
    public static Array<uint8> data = [];
    public static Array<uint8> key = string.bytes("0123456789abcdef0123456789abcdef");
    public static Array<uint8> tag = [];
    public static Array<uint8> aad = string.bytes("benchmark");
    public static Array<uint8> sealed = [];
}

private int() workload(string name, int size, string url) {
    Input.size = size;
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
    if (name == "random") {
        return () => crypto.randomBytes(Input.size).length;
    }
    if (name == "sha256") {
        return () => score(crypto.sha256(Input.data));
    }
    if (name == "sha512") {
        return () => score(crypto.sha512(Input.data));
    }

    if (name == "hmac") {
        return () => score(crypto.hmacSha256(Input.key, Input.data));
    }
    if (name == "hmac-verify") {
        Input.tag = crypto.hmacSha256(Input.key, Input.data);
        return () => {
            if (crypto.verifyHmacSha256(Input.key, Input.data, Input.tag)) {
                return 1;
            }
            return 0;
        };
    }
    if (name == "aes-seal") {
        return () => crypto.aesGcmSeal(Input.key, Input.data, Input.aad).length;
    }
    if (name == "aes-open") {
        Input.sealed = crypto.aesGcmSeal(Input.key, Input.data, Input.aad);
        return () => score(crypto.aesGcmOpen(Input.key, Input.sealed, Input.aad));
    }
    throw new ArgumentError("unknown workload");
}

protected int main() {
    Array<string> args = process.args();
    int size = (int) args[1];
    int repeats = (int) args[2];
    int warmups = (int) args[3];
    int samples = (int) args[4];
    int() run = workload(args[0], size, args[5]);
    for (int sample = 0; sample < warmups + samples; sample++) {
        int checksum = 0;
        int64 start = time.nowNanoSec();
        for (int i = 0; i < repeats; i++) {
            checksum += run();
        }
        int64 elapsed = time.nowNanoSec() - start;
        if (sample >= warmups) {
            trace(elapsed, checksum);
        }
    }
    return 0;
}
