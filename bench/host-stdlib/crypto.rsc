package hoststdlib;

use "std:crypto";
use "std:process";
use "std:string";
use "./measure.rsc";

private class Input {
    public static int size = 0;
    public static Array<uint8> data = [];
    public static Array<uint8> key = string.bytes("0123456789abcdef0123456789abcdef");
    public static Array<uint8> tag = [];
    public static Array<uint8> aad = string.bytes("benchmark");
    public static Array<uint8> sealed = [];
}

private int() workload(string name, int size) {
    Input.size = size;
    for (int i = 0; i < size; i++) {
        Input.data.push(97);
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
    measure(workload(args[0], (int) args[1]), args);
    return 0;
}
