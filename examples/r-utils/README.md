# RuneScript command-line utilities

Each `r-*.rsc` is a separate RuneScript program. `r-cat` uses the existing
[streaming cat example](../rcat.rsc). The applets share argument parsing and
stream helpers. The Linux VM package `rune.unix` provides OS calls, regular
expressions, and archive codecs. The applets don't shell out to the programs
they replace. `r-xargs` runs the command supplied as its operand.

## Run on Linux

Build the RuneScript CLI from this checkout. The launcher resolves imports
from the applet directory and keeps the caller's working directory for
operands. `r-bzip2`, `r-xz`, and `r-zstd` use `libarchive.so.13` in process.

```sh
go build -o /tmp/runescript ./cmd/runescript
export RUNESCRIPT=/tmp/runescript
examples/r-utils/r-utils --list
examples/r-utils/r-utils diff before.txt after.txt
examples/r-utils/install.sh ~/.local/bin
r-head -n 4 README.md
```

The installer places symlinks in the directory you pass it. They point back
to this checkout. Run an individual source with its library directory
explicitly set.

```sh
runescript run --module-dir examples/r-utils examples/r-utils/r-diff.rsc before.txt after.txt
```

Build the ASM-supported applets as native x86-64 executables with NASM and a
glibc-targeting C compiler.

```sh
cd examples/r-utils
"$RUNESCRIPT" build --target native -o /tmp/r-cat r-cat.rsc
"$RUNESCRIPT" build --target native -o /tmp/r-cmp r-cmp.rsc
"$RUNESCRIPT" build --target native -o /tmp/r-head r-head.rsc
```

## Supported commands

Each applet accepts `--help`. These implementations cover common operations
and a subset of each installed tool's flags and output formats.

| Applet | Supported operations |
| --- | --- |
| `r-awk` | One print rule with optional regex, `BEGIN`, or `END`. Supports `-F` with a literal delimiter and prints fields, record counts, field counts, or quoted strings. |
| `r-cat` | Stream files and standard input as raw bytes, with `-u`. |
| `r-chmod` | Octal modes and symbolic clauses such as `u+x,g-w`, with `-R`. |
| `r-cmp` | Compare bytes and report the first difference, with `-s` for status only. |
| `r-cp` | Copy files, with `-R` for directories, `-P` to copy links as links, `-n` to skip existing destinations, and `-v`. |
| `r-cut` | Select byte, character, or field ranges with `-b`, `-c`, or `-f`. Field mode also accepts `-d` and `-s`. |
| `r-df` | Read the Linux mount table and report total, used, and available space for mount points or paths. |
| `r-diff` | Compare two text files. Supports normal output, a whole-file unified hunk with `-u`, and brief output with `-q`. |
| `r-du` | Count disk blocks or apparent file sizes, with directory summaries and hard-link deduplication. |
| `r-file` | Identify common formats by file type and signature, with `-b`, `-i`, and `-L`. |
| `r-find` | Traverse paths with `-name`, `-type`, and `-maxdepth`, and print newline or NUL-delimited results. |
| `r-free` | Report physical and swap memory from `/proc/meminfo`, with selectable units. |
| `r-grep`, `r-rg` | Search with fixed strings or RE2 regular expressions. Includes case-insensitive, inverted, recursive, quiet, count, and filename modes. `r-rg` skips hidden entries while recursing unless passed `--hidden`. Ignore files and regex backreferences are unsupported. |
| `r-gzip`, `r-bzip2`, `r-xz`, `r-zstd` | Compress, decompress, test, or stream compressed files. Supports `-c`, `-d`, `-f`, `-k`, `-q`, and `-t`. Zstd keeps source files by default. |
| `r-head`, `r-tail` | Select lines or bytes with `-n` or `-c`. Tail also accepts a starting position with `+`. |
| `r-kill` | Send numeric or named signals to PIDs and list signal names with `-l`. |
| `r-ls` | List paths, with hidden or recursive listings, reverse order, and a basic long format. |
| `r-mv` | Rename files or directories on the same filesystem, with `-f`, `-n`, and `-v`. |
| `r-ps` | List PIDs, terminals, process state, and names from `/proc`. Use `-e` or `-A` for all visible processes. |
| `r-rm` | Remove files, empty directories with `-d`, or directory trees with `-r` or `-R`. |
| `r-sed` | Run one substitution with optional `g` or `p`, or a standalone `p` or `d`. Supports `-n`, `-E`, and `-e`. |
| `r-sort`, `r-uniq` | Sort text lexically or numerically, or collapse adjacent duplicates with optional counts and filters. |
| `r-tar` | Create, list, or extract archives, optionally gzip-compressed with `-z`. |
| `r-wc` | Count lines, words, characters, or bytes for files and standard input. |
| `r-xargs` | Run a command in batches from quoted or NUL-delimited input, with `-0`, `-n`, and `-r`. |
| `r-zip`, `r-unzip` | Create, list, and extract ZIP files, with recursive creation and a selectable extraction directory. |

Archive creation and extraction support regular files and directories.
Extraction refuses existing files and confines paths to the extraction
directory.

## Benchmark

Run the benchmark from the repository root. It uses temporary files and
compares exit statuses, outputs, or resulting files with the installed
commands. Each row is a single workload. Some commands have different
output layouts, so the runner compares the result of the operation, such as
the capacity reported by `df` or the contents of a ZIP archive.

```sh
python3 bench/r-utils/benchmark.py --runs 5
python3 bench/r-utils/benchmark.py --runs 5 cat cmp head
```

The [byte-comparison benchmark](../../bench/r-utils/inline-asm-results.md) measures the original loop, an inline-assembly variant, and the new scalar and SIMD runtime paths.

See the [measured results](../../README.md#r-utils-vs-installed-linux-commands).
