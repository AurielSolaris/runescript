# 56. Experimental Android DEX compilation

`runescript build --target dex` emits a standalone DEX 035 file. The compiler
can emit it without an Android SDK. Run these commands from the repository root.

```sh
go build -o ./runescript ./cmd/runescript
./runescript build --target dex -o classes.dex tests/testdata/dex/branch-call.rsc
```

Without `-o`, the compiler replaces the source extension with `.dex`. The
current subset covers top-level `int` and `int32` functions, integer literals,
parameter reads, integer comparisons in branches, and direct calls with up to
five arguments. The public entry is `runescript.generated.Program.main()`.
Local variables, checked arithmetic, nullable values, classes and exceptions
are outside the current subset and produce target diagnostics when encountered.

## Prepare a test emulator

Set `ANDROID_HOME` to your Android SDK directory and put a JDK on `PATH`.
Install Android Emulator, Platform Tools and Build Tools 36.0.0 through
SDK Manager. For the APK smoke test, also install SDK Platform 36 and
make `zip` available on the host.

Create and start an x86-64 virtual device in Android Studio's Device Manager.
The following system images are the two tested profiles.

| Profile | SDK Manager package | Tested revision |
| --- | --- | --- |
| Android 6.0 / API 23 | `system-images;android-23;google_apis;x86_64` | 33 |
| Android 17 / API 37 | `system-images;android-37.0;default;x86_64` | 6 |

Wait for Android to finish booting, then get the device serial.

```sh
"$ANDROID_HOME/platform-tools/adb" devices -l
```

## Run the smoke test on ART

Pass the actual device serial to the smoke script. Here it is
`emulator-5554`.

```sh
scripts/android/check-dex-on-art.sh ./runescript "$ANDROID_HOME" 36.0.0 emulator-5554
```

The script uses a separate test harness to invoke the RuneScript-generated DEX
under ART with verification enabled. The fixture exercises both paths of a
conditional and returns `42`. The API 23 and API 37 x86-64 test images have
both passed.

## Run the DEX in an Android activity

The APK smoke test builds a disposable APK, verifies its signing and
alignment, then installs, runs and removes it on the selected test device. A test-only Activity
loads the generated RuneScript DEX, reads a linked string resource and an asset,
and reports `RUNESCRIPT_APK_RESULT=42`.

```sh
scripts/android/check-dex-in-apk.sh ./runescript "$ANDROID_HOME" 36.0.0 emulator-5554
```

Both API 23 and API 37 test images passed this check. The test Activity is
compiled separately with D8. The application logic comes from RuneScript's
DEX writer.

The planned `--target apk` will package application DEX with a manifest and
resources and produce a signed installable APK. Follow the
[Android architecture and roadmap](../design/android-dex.md) for implementation
and compatibility details.
