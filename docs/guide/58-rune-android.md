# 58. Native Android apps with rune:android

`rune:android` builds native Android views and binds events directly to
RuneScript callbacks. The APK contains an emitted DEX launcher Activity and
the application code. Build Tools link resources, align the package, and
sign it with the selected keystore.

## Build and launch

Set `ANDROID_HOME` to the SDK root. Install SDK Platform 36 and Build Tools
36.0.0, and have a JDK on `PATH`. The builder uses
`~/.android/debug.keystore` by default. Android Studio creates this
development key when it builds a debug app. To provide an existing standard
debug keystore, pass `--android-keystore`.

```sh
go build -o ./runescript ./cmd/runescript
./runescript build --target apk --app-id org.example.runecounter \
  --app-label "RuneScript Counter" -o counter.apk examples/android/counter.rsc
"$ANDROID_HOME/platform-tools/adb" -s emulator-5554 install -r counter.apk
"$ANDROID_HOME/platform-tools/adb" -s emulator-5554 shell am start -n \
  org.example.runecounter/runescript.generated.RuneActivity
```

The generated debug app declares minimum API 23, target API 36, and one
exported launcher. A source file without an explicit output path produces
a sibling `.apk`. Use `--android-sdk` or `--android-build-tools` to select
the installed toolchain. Use `--android-res` and `--android-assets` to
package a resource tree or raw assets. APK builds use debug signing by default.
Use `--app-version-code` and `--app-version-name` to set Android package
version metadata. Both default to `1`.

## Release signing and multidex

Use `--android-release` with a caller-provided keystore and alias. Set
`RUNESCRIPT_ANDROID_KS_PASS` in the build environment for the keystore
password. If the key uses a separate password, set
`RUNESCRIPT_ANDROID_KEY_PASS` as well.

```sh
./runescript build --target apk --android-release --app-id org.example.runecounter \
  --app-version-code 2 --app-version-name 1.1 \
  --android-keystore release.jks --android-key-alias release \
  -o counter-release.apk examples/android/counter.rsc
```

The release manifest disables debugging. Both profiles align and verify
the signed APK. APK publication through Google Play has separate packaging
and policy requirements. [Android signing guide](https://developer.android.com/tools/apksigner)

The APK compiler automatically partitions large programs across
`classes.dex`, `classes2.dex`, and later entries. Each file has separate
DEX identifier pools. The Activity launcher and generated program entry
are placed first. ART loads the entries through the app class loader.
An indivisible method or generated class whose references exceed a DEX
pool limit produces a diagnostic. Standalone `--target dex` emits one file.
For testing, `--android-dex-limit N` reduces the per-file method, field,
type and prototype budgets.

[Android multidex documentation](https://developer.android.com/build/multidex)

## Templates and native views

A function returning `android.View` can end in the same
`template { … }` syntax used for `rune:dom` and `rune:ui`. Use
`{{ expression }}` for text or a child view. The initial components are
`Column`, `Row`, `Box`, `Scroll`, `Text`, `TextField`, and `Button`. Containers
take child views and text controls take text. The corresponding procedural
constructors are `column`, `row`, `box`, `text`, `textField`, and
`button`. Use `<Scroll>` or `android.scroll(view)` for a native vertical
`ScrollView` with one child. In a `Column`, wrap a child with
`android.fillHeight(view)` to use the remaining vertical space. This
lets a scrollable transcript share a column with a fixed composer.

## Keyed view composition

`android.keyedColumn(keys, factory)` takes an `Array<string>` and a
`View(string)` factory. Use `android.updateKeyedColumn(column, keys, factory)`
on the Activity thread to change the order or membership. Existing keys
retain their View instances and edited text. Each new key invokes the
factory and requires a fresh unattached View. Duplicate keys raise
`ArgumentError`. A removed key gets a fresh View if it returns.

The column is a native View and can be interpolated into a template or
used directly. Updates reattach the children in the supplied order, so
focus and selection across a reorder depend on Android. Use distinct keys
for distinct rows. Update content on an existing View explicitly.

[The counter example](../../examples/android/counter.rsc) uses
`on:click={{ increment }}` on a button and
`on:input={{ saveDraft }}` on a text field. Button callbacks have signature
`void()`. Input callbacks have signature `void(string)` and receive the
current text after an edit. The procedural `onInput(view, handler)` attaches
a text listener. `readText(view)` and `writeText(view, value)` access
native text controls.

## Inline, scoped and linked CSS

Use literal `style="…"` on a view, `css="…"` or `css:scope="…"` on
a component, and a project-local stylesheet link inside a template.

```html
<Column class="screen" css=".title { font-size: 24sp; }">
    <link rel="stylesheet" href="./counter.css" />
    <Text class="title" style="color: #203050;">RuneScript Counter</Text>
</Column>
```

The compiler reads the linked CSS relative to the source file and confines
reads to the project root. Selectors include component types, classes, IDs,
and descendants. The cascade uses selector specificity and source order,
with inline declarations taking precedence. Text color and font size can
inherit within the template. Supported declarations are `background-color`,
`color`, `padding`, `font-size`, and `flex-direction` for rows and columns.
Padding uses dp and text size uses sp. Legacy `px` spellings map to the
corresponding logical Android units. The compiler reports unsupported
selectors and properties.

## Bundled fonts

Put a TTF or OTF file under `res/font/` and pass the `res` directory to
`build --target apk --android-res`. AAPT2 records the font in the APK's
`resources.arsc` table and packages the file under `res/font/`. Pass its resource name without an extension
to `android.loadFont`. Load a face once and reuse the returned
`android.Font` across text views, buttons, and text fields.

```runescript
android.Font body = android.loadFont("body_regular");
android.View title = android.font(android.text("Welcome"), body);
```

`android.font` returns the same View so it can be interpolated in a
template or composed with other View modifiers. A missing or unreadable
font resource raises `ArgumentError`. Applying a font to a non-text View
raises `TypeError`. Individual font files work starting at API 23.
XML font families use platform font loading and require API 26 or newer.

## Routes, lifecycle and storage

| API | Behavior |
| --- | --- |
| `render(view)` | Mount one View tree directly into the Activity. |
| `route(name, factory)` | Register an `android.View()` factory for a named screen. |
| `navigate(name)` | Mount a fresh view for a registered route and save the previous name on the Back stack. |
| `back()` | Restore the previous named route and report whether one existed. Android Back uses the same stack. |
| `currentRoute()` | Read the current route name, which can be `string.null` before navigation. |
| `onResume(callback)`, `onPause(callback)`, `onDestroy(callback)` | Register a `void()` callback for the corresponding Activity event. Each registration replaces the callback for that event. |
| `get(key, default)`, `put(key, value)`, `remove(key)` | Read or modify app-private string preferences. Writes persist across process restarts. |
| `filesDir()` | Return the absolute path to the app's private persistent files directory. |
| `resourceString(name, fallback)` | Look up a string packaged with `--android-res` by resource name, using Android's current configuration. Return the fallback for a missing ID. |
| `assetText(path)` | Read an asset packaged with `--android-assets` as UTF-8 text, with a 1 MiB limit. Missing, oversized, or unreadable assets raise `ArgumentError`. |
| `sdkVersion()` | Read the connected device's Android API level. |
| `after(milliseconds, callback)` | Schedule a `void()` callback on the Activity's UI thread and return an `android.Task`. Delay must be between 0 and 2,147,483,647 ms. |
| `cancelTask(task)` | Remove a queued callback before it begins. Activity destruction clears its remaining callbacks. |
| `log(text)`, `finish()` | Log to the Android `RuneScript` tag or finish the Activity. |

### Native layout and document access

| Call | Behavior |
| --- | --- |
| `fillWidth(view)`, `weightWidth(view)`, `wrapWidth(view)` | Fill the available width, share free space in a horizontal layout, or fit the content. |
| `minSize(view, width, height)`, `maxTextWidth(view, width)` | Set minimum View dimensions or limit a TextView's width in dp. |
| `paddingEdges(view, left, top, right, bottom)` | Set padding independently on each edge in dp. |
| `gravity(view, flags)` | Apply Android gravity flags to a row, column or text View. For example, 17 centers content and 5 aligns it to the right. |
| `visible(view, shows)` | Show a View or hide it and remove it from layout. |
| `onClick(view, description, callback)` | Give a View a click action and an accessibility description. |
| `roundedBackground(view, fill, stroke, radius)` | Apply a rounded background with a fill, border color and radius in dp. |
| `gradientBackground(view, top, bottom)` | Apply a top-to-bottom background using two ARGB colors. |
| `systemBars(color, lightIcons)` | Set the system bar background and icon appearance for the current Activity. On edge-to-edge Android versions the color paints the Activity inset areas. |
| `hint(editor, text)`, `hintColor(editor, color)` | Set the placeholder and its ARGB color. |
| `allCaps(view, enabled)` | Enable or disable automatic uppercasing on a native text View. |
| `imageResource(name, description, size)` | Create a square image View from a packaged drawable, with an accessibility description and size in dp. |
| `root(name)`, `refresh()` | Navigate with an empty Back stack or rebuild the current route. |
| `scrollEnd(view)`, `copyText(text)` | Scroll a scroll View to the bottom or copy plain text to the system clipboard. |
| `pickFolder(callback)` | Open Android's folder picker. The Activity-scoped callback receives a content URI or `string.null` when cancelled. |
| `openDocumentFd(folder, name)` | Open a direct child of the picked folder for reading. The caller owns the returned file descriptor. A negative result indicates failure. |
| `closeDocumentFd(fd)` | Close a descriptor obtained with `openDocumentFd`. Duplicate it first if a native worker needs its own lifetime. |

For HTTP and HTTPS on Android, use [`std:http`](49-std-http.md). For a
filesystem path, use `std:fs.exists`.

The generated Activity uses a title-bar-free theme. On Android 15 and newer,
it pads the view host for system bars, display cutouts, and the software
keyboard. Screen styles still apply inside that host on every route.

The generated launcher enters `main()` on the Activity thread. Register
routes and lifecycle callbacks there. The launcher saves the current route
and named Back stack in Android instance state. Keep durable settings in
storage and recreate Views through route factories. Preference writes are
synchronous, so use them for small values.

This milestone covers Activity applications and basic native events.
Services, receivers, providers, permissions, deep links, automatic reactive
template blocks, broader JNI bindings and AAB have separate scope in the
[Android target roadmap](../design/android-dex.md).

## Test on an emulator

```sh
scripts/android/check-android-app.sh ./runescript "$ANDROID_HOME" 36.0.0 emulator-5554
```

The smoke test uses Python 3 and ADB to inspect native widgets, send input,
navigate through the app, and check that state survives a process restart.
See the [emulator setup guide](57-android-dex.md#prepare-a-test-emulator)
for the API 23 and API 37 images.

The counter smoke test passed on the API 23 and API 37 x86-64 emulator
images. It checks that the linked stylesheet changes native layout and that
text entry, click handlers, Android Back, and persisted state work in the
installed APK. Physical devices and other Android builds require their own
verification.

Force the same counter to cross DEX boundaries and run the release fixture.

```sh
RUNESCRIPT_ANDROID_DEX_LIMIT=55 scripts/android/check-android-app.sh \
  ./runescript "$ANDROID_HOME" 36.0.0 emulator-5554
scripts/android/check-android-features.sh ./runescript "$ANDROID_HOME" 36.0.0 emulator-5554
```

Both checks passed on the API 23 and API 37 images. The release fixture
generates a disposable signing key and asserts resource lookup, asset reads
and errors, and state reuse across keyed updates.

A manual test on a physical Android phone confirmed that the release-signed
three-DEX counter installed and launched, accepted text edits, and showed
the incremented count and Back button below the status bar. The phone model,
ABI and Android version were unrecorded. The emulator smoke test also checks
that both route headings stay below the status bar.
