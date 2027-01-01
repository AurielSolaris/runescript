package main;

use "rune:android";
use "rune:jni";

protected int main() {
    if (jni.callLong("Difference", (int64)4294967300, (int64)5) != (int64)4294967295) {
        throw new Error("JNI long arguments or result");
    }
    if (jni.callString("Echo", "é🙂") != "é🙂") {
        throw new Error("JNI string argument or result");
    }
    int64 input = (int64)4294967300;
    if (jni.callLongString("Measure", input, "é🙂") != input + (int64)3) {
        throw new Error("JNI mixed arguments or long result");
    }
    if (jni.callStringLong("Lookup", input) != "é🙂" || !jni.callStringLong("Lookup", (int64)0).isNull) {
        throw new Error("JNI long argument or nullable string result");
    }
    android.log(android.assetText("marker.txt"));
    return 0;
}
