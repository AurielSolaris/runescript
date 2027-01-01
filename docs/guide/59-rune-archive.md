# 59. ZIP, TAR and gzip with rune:archive

Use `rune:archive` to package regular files as in-memory entries and to
compress or decompress byte arrays. It runs in the Go VM and in RuneScript
DEX under ART. The Android app's archive code is independent of APK signing
and packaging.

```actionscript
package main;

use "rune:archive";

protected int main() {
    archive.Entry entry = archive.entry("notes/hello.txt", [72, 105, 10]);
    Array<uint8> zipped = archive.zip([entry]);
    Array<archive.Entry> open = archive.unzip(zipped);
    trace(archive.name(open[0]), archive.bytes(open[0]).length);
    return 0;
}
```

This prints `notes/hello.txt 3`. The entry snapshots its payload when
created. Reading the payload returns a new byte array.

| Function | Input and result |
| --- | --- |
| `entry(name, bytes)` | Make an `archive.Entry` from a relative path and `Array<uint8>`. |
| `name(entry)` | Get the entry's relative name. |
| `bytes(entry)` | Copy the payload into an `Array<uint8>`. |
| `zip(entries)`, `unzip(bytes)` | Convert between `Array<archive.Entry>` and a ZIP byte array. ZIP writes use Deflate. |
| `tar(entries)`, `untar(bytes)` | Convert between entries and a USTAR byte array. Use regular files with printable ASCII names of at most 100 bytes. |
| `gzip(bytes)`, `gunzip(bytes)` | Compress or decompress a byte array. Compose `gzip(tar(entries))` for a compressed TAR. |

The archive API handles regular-file payloads and preserves entry order.
Names use forward slashes, and ZIP supports UTF-8 names. Absolute paths,
parent traversal, ambiguous separators, and duplicate names raise
`ArgumentError`. Invalid archives and exceeded limits also raise
`ArgumentError`. Each archive is limited to 4,096 entries and 16 MiB of
compressed or expanded content. The functions operate on bytes in memory
and have no filesystem extraction side effects.

Coverage consists of standard ZIP and USTAR regular-file entries and gzip.
Use a filesystem or Android app storage API to read or persist a byte
array. ZIP64, archive encryption, link and device entries, PAX extensions,
and streaming file extraction are outside the current API. On Android,
ZIP reads validate the entry stream and directory count. Central-directory
metadata such as Unix file modes is ignored, and decoded payloads are
returned as bytes.

Run the round-trip and validation fixture in the VM and on an Android
emulator. The fixture exercises ZIP, USTAR, gzip, and invalid inputs.

```sh
./runescript run tests/testdata/dex/archive.rsc
scripts/android/check-dex-on-art.sh ./runescript "$ANDROID_HOME" 36.0.0 \
  emulator-5554 tests/testdata/dex/archive.rsc
```

The fixture returns status `42` when it succeeds.
