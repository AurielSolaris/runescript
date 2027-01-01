#!/usr/bin/env bash
# Install a release-signed fixture that exercises Android features under ART.
set -euo pipefail
if [[ $# != 4 ]]; then
    echo "usage: $0 RUNESCRIPT ANDROID_SDK BUILD_TOOLS_VERSION DEVICE_SERIAL" >&2
    exit 2
fi
runescript=$1
sdk=$2
tools="$sdk/build-tools/$3"
serial=$4
adb="$sdk/platform-tools/adb"
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
fixture="$root/tests/testdata/android"
pkg=org.runescript.androidfeatures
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
mkdir "$work/assets"
marker="RUNESCRIPT_ANDROID_FEATURES_OK_${work##*/}"
printf '%s' "$marker" > "$work/assets/marker.txt"
head -c 1048577 /dev/zero > "$work/assets/oversized.txt"
# This key and its password are disposable test data.
export RUNESCRIPT_ANDROID_KS_PASS=fixture-password
keytool -genkeypair -keyalg RSA -keysize 2048 -validity 30     -alias fixture -dname "CN=RuneScript Test" -keystore "$work/test.p12"     -storepass:env RUNESCRIPT_ANDROID_KS_PASS -noprompt >/dev/null 2>&1
"$runescript" build --target apk --android-sdk "$sdk" --android-build-tools "$3"     --app-id "$pkg" --app-version-code 7 --app-version-name "7.0 & test"     --android-release --android-keystore "$work/test.p12" --android-key-alias fixture     --android-res "$fixture/res" --android-assets "$work/assets"     -o "$work/features.apk" "$fixture/features.rsc"
"$tools/apksigner" verify "$work/features.apk"
"$tools/zipalign" -c -P 16 4 "$work/features.apk"
badging=$("$tools/aapt2" dump badging "$work/features.apk")
grep -q "versionCode='7'" <<< "$badging"
if grep -q '^application-debuggable' <<< "$badging"; then
    echo "Release APK is debuggable" >&2
    exit 1
fi
"$adb" -s "$serial" install --no-incremental "$work/features.apk"
installed=true
"$adb" -s "$serial" shell am start -W -n "$pkg/runescript.generated.RuneActivity"
for _ in {1..10}; do
    logs=$("$adb" -s "$serial" logcat -d -s RuneScript:I)
    if grep -Fq "$marker" <<< "$logs"; then
        echo "RUNESCRIPT_ANDROID_FEATURES=ok"
        exit 0
    fi
    sleep 1
done
"$adb" -s "$serial" logcat -d -s AndroidRuntime:E
exit 1
