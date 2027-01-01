# 60. Android databases and native libraries

`rune:room` and `rune:jni` are available in `build --target apk`. The
generated application calls the Android platform and any supplied native
library directly.

## App-private SQLite with rune:room

The Android implementation uses the platform's SQLite database and cursor
APIs. A Database handle belongs to the caller, which closes it when done.
For an Activity-owned handle, register a close callback with
`android.onDestroy`.

| API | Behavior |
| --- | --- |
| `open(filename)`, `close(db)` | Open or create a database in the app's private database directory and release its handle. A filename starts with an ASCII letter or digit and may contain letters, digits, underscores, dots, and hyphens, up to 101 characters. |
| `execute(db, sql, args)` | Execute a statement with bound string or null values. Put each value in `Array<string>` in placeholder order. |
| `query(db, sql, args)` | Return `Array<Array<string>>` in cursor order. Cells use SQLite cursor text conversion, and SQL NULL becomes `string.null`. The cursor is closed before the call returns. |
| `version(db)`, `setVersion(db, n)` | Read and write the database schema version. A fresh database starts at zero. |
| `transaction(db, callback)` | Run a synchronous `void()` callback. Commit when it returns, and roll back when it throws. |

Bind each user-supplied value rather than constructing SQL with string
concatenation. Use `ORDER BY` for a stable row order and page larger
queries because the result is materialized. SQLite failures surface as
RuneScript `Error` values. Transaction callbacks run on the calling thread.
Keep work on the Activity thread small.

```actionscript
use "rune:room";

private void save(room.Database db, string message) {
    room.execute(db, "INSERT INTO message(body) VALUES (?)", [message]);
}
```

This first version exposes SQL and explicit schema changes. AndroidX Room
annotations, DAO generation, and automatic schema migrations are outside
this API. Use a separate migration plan before opening an existing app
database with its production schema.

[Android SQLiteDatabase API](https://developer.android.com/reference/android/database/sqlite/SQLiteDatabase)

## C and C++ with rune:jni

Pass `--android-jni-source` once for each C or C++ source file. The Android
NDK compiles and links the sources at API 23, and the APK packages a
`librunescript_jni.so` for each selected ABI. `--android-jni-abis` defaults
to `arm64-v8a,x86_64`. Set `--android-ndk` or `ANDROID_NDK_HOME` to choose
an NDK. The SDK's NDK 28.2.13676358 is the default.

```sh
runescript build --target apk --app-id org.example.jnidemo \
  --android-jni-source example.c --android-jni-source example.cpp main.rsc
```

All bindings take a literal name consisting of an ASCII letter followed
by up to 95 ASCII letters or digits.

| RuneScript API | Native export |
| --- | --- |
| `jni.callLong(name, a, b)` | `Java_runescript_generated_JniBridge_long<Name>` with signature `jlong(JNIEnv*, jclass, jlong, jlong)`. The inputs and result are signed 64-bit values. |
| `jni.callString(name, value)` | `Java_runescript_generated_JniBridge_text<Name>` with signature `jstring(JNIEnv*, jclass, jstring)`. Java null results become `string.null`. |
| `jni.callLongString(name, handle, value)` | `Java_runescript_generated_JniBridge_handleText<Name>` with signature `jlong(JNIEnv*, jclass, jlong, jstring)`. |
| `jni.callStringLong(name, handle)` | `Java_runescript_generated_JniBridge_readHandle<Name>` with signature `jstring(JNIEnv*, jclass, jlong)`. Java null results become `string.null`. |

Each call executes on the calling thread. Native code owns any workers it
creates. Copy Java string contents before passing work to another thread.
An Activity can use `android.after` to check for ready results and update
Views on the UI thread.

For example, this implements `jni.callLong("Or", a, b)`. Use JNI string
functions for string access, and preserve Unicode when choosing their
UTF-16 or Modified UTF-8 interfaces.

```c
#include <jni.h>

JNIEXPORT jlong JNICALL
Java_runescript_generated_JniBridge_longOr(
    JNIEnv *env, jclass bridge, jlong a, jlong b
) {
    (void)env;
    (void)bridge;
    return a | b;
}
```

Mark JNI exports with `JNIEXPORT`. For C++, add `extern "C"`. The build
checks every requested export and checks ABI and 16 KiB ELF segment
alignment before packaging. C++ links the NDK C++ runtime statically where
the supplied code uses it. Audit the sources and linked runtime notices
when distributing the application. The library is loaded on first use.
Calls are synchronous. Keep JNI code separate from desktop inline C and
assembly sources. This first frontend has no callback, worker, or byte-array
binding.

[Android NDK toolchain](https://developer.android.com/ndk/guides/other_build_systems) · [JNI guidance](https://developer.android.com/training/articles/perf-jni) · [16 KiB page compatibility](https://developer.android.com/guide/practices/page-sizes)

## Test on Android

The Android features fixture tests database initialization, bound values,
NULL, rollback, and error handling. The JNI fixture checks both C and C++
exports, including wide arguments and Unicode strings.

```sh
scripts/android/check-android-features.sh ./runescript "$ANDROID_HOME" 36.0.0 emulator-5554
scripts/android/check-android-jni.sh ./runescript "$ANDROID_HOME" 36.0.0 emulator-5554
```

Both fixtures passed on the API 23 and API 37 x86-64 emulators. The
NekoChat pilot also passed send, scripted JNI reply, cancellation, and
transcript recovery after a process restart on both. The arm64-v8a
library was cross-compiled and its ELF and required exports were
verified. Physical arm64 execution remains to be tested.
