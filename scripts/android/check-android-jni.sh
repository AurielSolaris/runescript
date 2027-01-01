#!/usr/bin/env bash
set -euo pipefail
if [[ $# != 4 ]]; then
    echo "usage: $0 RUNESCRIPT ANDROID_SDK BUILD_TOOLS_VERSION DEVICE_SERIAL" >&2
    exit 2
fi
runescript=$1
sdk=$2
serial=$4
adb="$sdk/platform-tools/adb"
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
fixture="$root/tests/testdata/android"
pkg=org.runescript.jnifixture
work=$(mktemp -d)
installed=false
cleanup() {
    if "$installed"; then "$adb" -s "$serial" uninstall "$pkg" >/dev/null || true; fi
    rm -rf "$work"
}
trap cleanup EXIT
if installed_path=$("$adb" -s "$serial" shell pm path "$pkg") && grep -q '^package:' <<< "$installed_path"; then
    echo "Test package already exists on $serial" >&2
    exit 1
fi
marker="RUNESCRIPT_JNI_OK_${work##*/}"
mkdir "$work/assets"
printf '%s' "$marker" > "$work/assets/marker.txt"
"$runescript" build --target apk --android-sdk "$sdk" --android-build-tools "$3"     --app-id "$pkg" --android-assets "$work/assets"     --android-jni-source "$fixture/jni_fixture.c" --android-jni-source "$fixture/jni_fixture.cpp"     -o "$work/jni.apk" "$fixture/jni.rsc"
entries=$(unzip -Z1 "$work/jni.apk")
for abi in arm64-v8a x86_64; do
    grep -Fxq "lib/$abi/librunescript_jni.so" <<< "$entries"
done
"$adb" -s "$serial" install --no-incremental "$work/jni.apk"
installed=true
"$adb" -s "$serial" shell am start -W -n "$pkg/runescript.generated.RuneActivity"
for _ in {1..10}; do
    logs=$("$adb" -s "$serial" logcat -d -s RuneScript:I)
    if grep -Fq "$marker" <<< "$logs"; then
        echo "RUNESCRIPT_ANDROID_JNI=ok"
        exit 0
    fi
    sleep 1
done
"$adb" -s "$serial" logcat -d -s AndroidRuntime:E
exit 1
