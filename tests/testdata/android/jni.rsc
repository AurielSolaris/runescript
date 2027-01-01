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
    android.log(android.assetText("marker.txt"));
    return 0;
}
