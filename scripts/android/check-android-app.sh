#!/usr/bin/env bash
# Build a compiler-generated APK and exercise its native widget tree.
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
pkg=org.runescript.androidsmoke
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
dex_flags=()
if [[ -n ${RUNESCRIPT_ANDROID_DEX_LIMIT:-} ]]; then
    dex_flags=(--android-dex-limit "$RUNESCRIPT_ANDROID_DEX_LIMIT")
fi
"$runescript" build --target apk "${dex_flags[@]}" --android-sdk "$sdk" --android-build-tools "$3" \
    --app-id "$pkg" --app-label "RuneScript Android Smoke" \
    -o "$work/smoke.apk" "$root/examples/android/counter.rsc"
if [[ ${#dex_flags[@]} -ne 0 ]]; then
    unzip -p "$work/smoke.apk" classes2.dex > "$work/classes2.dex"
    "$sdk/build-tools/$3/dexdump" "$work/classes2.dex" > /dev/null
fi
"$adb" -s "$serial" install --no-incremental "$work/smoke.apk"
installed=true
python3 - "$adb" "$serial" "$pkg" <<'PY'
import re
import subprocess
import sys
import time
import xml.etree.ElementTree as ET

adb, serial, package = sys.argv[1:]
remote = "/data/local/tmp/runescript-android-smoke.xml"

def shell(*args):
    return subprocess.check_output([adb, "-s", serial, "shell", *args], text=True)

def node(text, role=None):
    last = ""
    for _ in range(5):
        shell("uiautomator", "dump", remote)
        last = shell("cat", remote).strip()
        nodes = list(ET.fromstring(last).iter("node"))
        if any(n.attrib.get("resource-id") == "android:id/action_bar" for n in nodes):
            raise AssertionError("The platform action bar obscures the test app")
        for n in nodes:
            if n.attrib.get("package") != package:
                continue
            if n.attrib.get("text", "").casefold() == text.casefold() and (
                role is None or n.attrib.get("class") == role
            ):
                return n
        time.sleep(0.25)
    raise AssertionError(f"Missing {text!r} in {last}")

def bounds(n):
    return tuple(map(int, re.findall(r"\d+", n.attrib["bounds"])))

def tap(text, role):
    x1, y1, x2, y2 = bounds(node(text, role))
    shell("input", "tap", str((x1 + x2) // 2), str((y1 + y2) // 2))

def launch():
    result = shell("am", "start", "-W", "-n", package + "/runescript.generated.RuneActivity")
    if "Status: ok" not in result:
        raise AssertionError(result)

def assert_below_status_bar(n):
    displays = shell("dumpsys", "window", "displays")
    status = re.search(r"type=statusBars frame=\[0,0\]\[\d+,(\d+)\] visible=true", displays)
    densities = re.findall(r"density: (\d+)", shell("wm", "density"))
    stylesheet_padding = int(densities[-1]) // 10  # 16 dp of the configured 24 dp
    minimum_y = (int(status[1]) if status else 0) + stylesheet_padding
    if bounds(n)[1] < minimum_y:
        raise AssertionError(f"View {n.attrib} is above the safe top {minimum_y}")

try:
    launch()
    heading = node("RuneScript Counter", "android.widget.TextView")
    assert_below_status_bar(heading)
    if bounds(heading)[0] < 20:
        raise AssertionError("The linked stylesheet did not pad the screen")
    node("Count: 0", "android.widget.TextView")
    tap("Editable text", "android.widget.EditText")
    shell("input", "keyevent", "KEYCODE_MOVE_END")
    shell("input", "text", "Edited")
    shell("input", "keyevent", "4")
    node("Editable textEdited", "android.widget.EditText")
    tap("Increment", "android.widget.Button")
    assert_below_status_bar(node("Saved: 1", "android.widget.TextView"))
    node("Back", "android.widget.Button")
    shell("input", "keyevent", "4")
    node("Count: 1", "android.widget.TextView")
    shell("input", "keyevent", "HOME")
    shell("am", "force-stop", package)
    launch()
    node("Count: 1", "android.widget.TextView")
    node("Editable textEdited", "android.widget.EditText")
    print("RUNESCRIPT_ANDROID_SMOKE=ok")
finally:
    shell("rm", "-f", remote)
PY
