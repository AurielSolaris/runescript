#!/usr/bin/env bash
# Exercise RuneScript DEX in an Android app process with a test-only Activity.
set -euo pipefail

if [[ $# != 4 ]]; then
    echo "usage: $0 RUNESCRIPT ANDROID_SDK BUILD_TOOLS_VERSION DEVICE_SERIAL" >&2
    exit 2
fi

runescript=$1
sdk=$2
build_tools="$sdk/build-tools/$3"
serial=$4
adb="$sdk/platform-tools/adb"
platform="$sdk/platforms/android-36/android.jar"
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
work=$(mktemp -d)
run_id=$(basename "$work")
package=org.runescript.dexfixture
component="$package/.ProbeActivity"
installed=false
cleanup() {
    if "$installed"; then
        "$adb" -s "$serial" uninstall "$package" >/dev/null || true
    fi
    rm -rf "$work"
}
trap cleanup EXIT

cat > "$work/AndroidManifest.xml" <<'XML'
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="org.runescript.dexfixture"
    android:versionCode="1" android:versionName="1">
  <uses-sdk android:minSdkVersion="23" android:targetSdkVersion="36"/>
  <application android:label="@string/smoke_label">
    <activity android:name=".ProbeActivity" android:exported="true">
      <intent-filter>
        <action android:name="android.intent.action.MAIN"/>
        <category android:name="android.intent.category.LAUNCHER"/>
      </intent-filter>
    </activity>
  </application>
</manifest>
XML

cat > "$work/ProbeActivity.java" <<'JAVA'
package org.runescript.dexfixture;

public final class ProbeActivity extends android.app.Activity {
    @Override public void onCreate(android.os.Bundle state) {
        super.onCreate(state);
        try {
            int result = (Integer) Class.forName("runescript.generated.Program").getMethod("main").invoke(null);
            int label = getResources().getIdentifier("smoke_label", "string", getPackageName());
            try (java.io.InputStream asset = getAssets().open("probe.txt")) {
                if (asset.read() != 'R') {
                    throw new AssertionError("Unexpected fixture asset");
                }
            }
            if (result != 42 || label == 0) {
                throw new AssertionError("Unexpected program result or missing resource");
            }
            android.widget.TextView view = new android.widget.TextView(this);
            view.setText(getString(label) + " " + result);
            setContentView(view);
            android.util.Log.i("RuneScriptAPK", "RUNESCRIPT_APK_RESULT=" + result + ":" +
                    getIntent().getStringExtra("run_id"));
        } catch (Exception error) {
            throw new IllegalStateException("RuneScript APK fixture failed", error);
        }
    }
}
JAVA

mkdir -p "$work/java" "$work/res/values" "$work/assets"
printf '%s\n' '<resources><string name="smoke_label">RuneScript smoke test</string></resources>' > "$work/res/values/strings.xml"
printf 'RuneScript\n' > "$work/assets/probe.txt"

javac --release 8 -Xlint:-options -cp "$platform" -d "$work/java" "$work/ProbeActivity.java"
"$build_tools/d8" --min-api 23 --lib "$platform" --output "$work" \
    "$work/java/org/runescript/dexfixture/ProbeActivity.class"
"$runescript" build --target dex -o "$work/classes2.dex" "$root/tests/testdata/dex/branch-call.rsc"
"$build_tools/aapt2" compile --dir "$work/res" -o "$work/res.zip"
"$build_tools/aapt2" link -I "$platform" --manifest "$work/AndroidManifest.xml" -A "$work/assets" \
    -o "$work/unsigned.apk" "$work/res.zip"
(cd "$work" && zip -q -X unsigned.apk classes.dex classes2.dex)
"$build_tools/zipalign" -P 16 -f 4 "$work/unsigned.apk" "$work/aligned.apk"
keytool -genkeypair -noprompt -keystore "$work/probe.p12" -storepass disposable-fixture \
    -alias probe -dname 'CN=RuneScript disposable APK fixture' -keyalg RSA -keysize 2048 -validity 7 >/dev/null 2>&1
"$build_tools/apksigner" sign --ks "$work/probe.p12" --ks-pass pass:disposable-fixture \
    --out "$work/probe.apk" "$work/aligned.apk"
"$build_tools/apksigner" verify --verbose "$work/probe.apk"
"$build_tools/zipalign" -c -P 16 4 "$work/probe.apk"

if package_paths=$("$adb" -s "$serial" shell pm path "$package") && grep -q '^package:' <<< "$package_paths"; then
    echo "Test package already exists on $serial" >&2
    exit 1
fi
"$adb" -s "$serial" install --no-incremental "$work/probe.apk"
installed=true
launch=$("$adb" -s "$serial" shell am start -W -n "$component" --es run_id "$run_id")
printf '%s\n' "$launch"
grep -q 'Status: ok' <<< "$launch"
for ((i=0; i<15; i++)); do
    logs=$("$adb" -s "$serial" logcat -d -s RuneScriptAPK:I)
    if grep -Fq "RUNESCRIPT_APK_RESULT=42:$run_id" <<< "$logs"; then
        echo "RUNESCRIPT_APK_RESULT=42"
        exit 0
    fi
    sleep 1
done
printf '%s\n' "$logs" >&2
echo "The Activity did not report the expected result" >&2
exit 1
