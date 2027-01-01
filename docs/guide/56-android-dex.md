# 56. Experimental Android DEX compilation

`runescript build --target dex` emits a standalone DEX 035 file. The compiler
can emit it without an Android SDK. Run these commands from the repository root.

```sh
go build -o ./runescript ./cmd/runescript
./runescript build --target dex -o classes.dex tests/testdata/dex/branch-call.rsc
```

Without `-o`, the compiler replaces the source extension with `.dex`. The public
smoke-test entry is `runescript.generated.Program.main()`. The emitter supports
these core features.

| Area | Supported in standalone DEX |
| --- | --- |
| Scalars | Typed nulls, signed and unsigned integers, IEEE floats, booleans, Unicode chars and strings. Includes checked arithmetic, widening, conversions and short-circuit evaluation. |
| Control flow | Local variables, conditionals, loops, early exits, typed catches and `finally`. |
| Objects | Struct copies and equality, class identity, constructors, inheritance, interface dispatch, properties and lazy static fields. |
| Calls | Cross-module direct calls, noncapturing functions and bound methods. Generated calls currently accept up to eight argument words. |
| Collections | Growable arrays, checked indexing, slicing, stable sort and sets. |
| Text | Interpolation, trace, UTF-8 byte operations and selected `std:string` functions including `len`, `index`, `lastIndex`, `runeCount`, `slice`, `compare`, `trimSpace` and `bytes`. |

Unsupported standard library calls, browser features, and native inline
code produce target diagnostics. A standalone build emits one DEX file and
includes source line positions. Android platform bindings, application
packaging and Android APIs are covered by the [APK and native app guide](57-rune-android.md).

## Performance

The compiler chooses short constant encodings and invokes methods directly
when the assigned registers fit. It removes null guards for locals whose
initializer and every assignment are proven present. Eligible signed integer
addition, subtraction and multiplication use checked primitive register
arithmetic, with boxed values at nullable language boundaries.

RuneScript's executable output comes directly from the DEX backend. R8 is
outside this workflow. SIMD or CPU-specific acceleration can be considered
for measured bottlenecks through ART-compatible APIs or a separate native
binding, with fallback paths for other Android ABIs.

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
both passed. The core and numeric fixtures also compare stdout against the
RuneScript VM.

```sh
scripts/android/check-dex-on-art.sh ./runescript "$ANDROID_HOME" 36.0.0 emulator-5554 tests/testdata/dex/core.rsc
scripts/android/check-dex-on-art.sh ./runescript "$ANDROID_HOME" 36.0.0 emulator-5554 tests/testdata/dex/numeric-parity.rsc
```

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

The [native Android guide](57-rune-android.md) covers the compiler-generated
launcher and `--target apk`. Follow the [Android architecture and roadmap](../design/android-dex.md)
for compatibility details.
