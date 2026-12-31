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

## Run the smoke test on ART

Install Android SDK Platform Tools and Build Tools 36.0.0 and have a JDK on
`PATH`. Start an Android virtual device in Device Manager or connect an Android
test device with ADB. Use its actual serial from `adb devices`.

```sh
scripts/android/check-dex-on-art.sh ./runescript "$ANDROID_HOME" 36.0.0 emulator-5554
```

The script uses a separate test harness to invoke the RuneScript-generated DEX
under ART with verification enabled. The fixture exercises both paths of a
conditional and returns `42`. An Android 6.0/API 23 x86-64 image has passed this
test. The current-image test remains pending.

The planned `--target apk` will package application DEX with a manifest and
resources and produce a signed installable APK. Follow the
[Android architecture and roadmap](../design/android-dex.md) for implementation
and compatibility details.
