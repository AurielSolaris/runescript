#!/usr/bin/env bash
# Run the RuneScript smoke fixture on ART without the RuneScript APK builder.
set -euo pipefail

if [[ $# != 4 && $# != 5 ]]; then
    echo "usage: $0 RUNESCRIPT ANDROID_SDK BUILD_TOOLS_VERSION DEVICE_SERIAL [FIXTURE]" >&2
    exit 2
fi

runescript=$1
sdk=$2
build_tools="$sdk/build-tools/$3"
adb="$sdk/platform-tools/adb"
serial=$4
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
fixture=${5:-"$root/tests/testdata/dex/branch-call.rsc"}
work=$(mktemp -d)
remote=
cleanup() {
    if [[ -n $remote ]]; then
        "$adb" -s "$serial" shell rm -rf "$remote" >/dev/null || true
    fi
    rm -rf "$work"
}
trap cleanup EXIT

reference=0
"$runescript" run "$fixture" >"$work/reference.out" || reference=$?
if [[ $reference != 42 ]]; then
    echo "RuneScript reference returned $reference, expected 42" >&2
    exit 1
fi

mkdir "$work/program"
"$runescript" build --target dex -o "$work/program/classes.dex" "$fixture"
"$build_tools/dexdump" "$work/program/classes.dex"
sha256sum "$work/program/classes.dex"
jar --create --file "$work/program.jar" --no-manifest -C "$work/program" classes.dex

cat > "$work/DexSmoke.java" <<'JAVA'
public final class DexSmoke {
    public static void main(String[] args) throws ReflectiveOperationException {
        Class<?> program = Class.forName("runescript.generated.Program");
        int actual = (Integer) program.getMethod("main").invoke(null);
        int expected = Integer.parseInt(args[0]);
        if (actual != expected) {
            throw new AssertionError("RuneScript returned " + actual + ", expected " + expected);
        }
        System.out.println("RUNESCRIPT_DEX_RESULT=" + actual);
    }
}
JAVA

javac --release 8 -Xlint:-options -d "$work" "$work/DexSmoke.java"
"$build_tools/d8" --min-api 23 --output "$work/harness.jar" "$work/DexSmoke.class"

"$adb" -s "$serial" shell 'getprop ro.build.version.sdk; getprop ro.product.cpu.abi; getprop ro.build.fingerprint'
remote=$("$adb" -s "$serial" shell mktemp -d /data/local/tmp/runescript-dex.XXXXXX | tr -d '\r')
if [[ ! $remote =~ ^/data/local/tmp/runescript-dex\.[a-zA-Z0-9]+$ ]]; then
    remote=
    echo "Android shell did not provide an expected temporary path" >&2
    exit 1
fi
"$adb" -s "$serial" push "$work/program.jar" "$work/harness.jar" "$remote/"
"$adb" -s "$serial" shell dalvikvm -Xverify:all -cp "$remote/harness.jar:$remote/program.jar" DexSmoke "$reference" |
    sed 's/\r$//' | tee "$work/art.out"
tail -n 1 "$work/art.out" | grep -qx "RUNESCRIPT_DEX_RESULT=$reference"
sed '$d' "$work/art.out" >"$work/art-trace.out"
diff -u "$work/reference.out" "$work/art-trace.out"
