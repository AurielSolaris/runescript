# RuneScript Levenshtein race

[Ben Dicken’s visualization](https://benjdd.com/languages3/) inspired the bouncing markers.
The [updated benchmark suite](https://github.com/bddicken/languages/tree/48fce55eef1aab3d88cbc969ae0824d6fca31fcc/levenshtein)
supplies the word file and comparison programs. All timings were collected locally.

The driver reads 72 ASCII words from the input file, one per line.
RuneScript's distances function returns the 2,556 distances for i < j.
Each distance call allocates two Wagner–Fischer rows, uses the shorter word for the columns
and swaps the rows after each pass. It uses byte slices for compatibility with all targets.
The sum of the returned array is computed after timing and must equal 554,324.

Each command performs one full warmup and one timed invocation in the same process.
The reference runners use 1 ms budgets so that each call exceeds the budget.
The JS and PHP comparison drivers use the upstream distance functions with new loops for unique pairs.
The Python driver passes the words as arguments. RuneScript reads time.nowNanoSec()
immediately before and after distances. The VM uses Go's monotonic clock, the native
build uses CLOCK_MONOTONIC and JavaScript uses performance.now().
The other runners use in-process clocks. File reading, startup, compilation, warmup and summation
are outside the timing interval. RS-ASM shows the median of three processes. Other lanes show one timed call each.

RS-ASM runs the native executable generated through NASM. RS-JS uses the same emitted module
on Bun and Node. RS-VM denotes the default closure engine and the experimental register flag.
The register engine can delegate functions with arrays and host calls to the closure engine.
The comparison measures the selected modes as a whole.

One crossing represents one timed invocation. All-Languages.mp4 slows time by a factor of five.
RuneScript.mp4 uses real time so the slowest VM finishes a crossing.

## Reproduce

Start in this directory with the pinned reference repository checked out separately.
Set REF to the absolute path of its levenshtein directory.
Rendering uses Python with Pillow, Fontconfig, Inter, JetBrains Mono and FFmpeg with libx264.

```sh
(cd "$REF" &&
  gcc -O3 -I../lib/c ../lib/c/benchmark.c c/*.c -o c/run -lm &&
  g++ -march=native -std=c++23 -O3 -Ofast -I../lib/cpp cpp/run.cpp -o cpp/run &&
  javac -cp ../lib/java jvm/*.java)
go build -o /tmp/rscgraph ../../cmd/runescript
python3 measure.py "$REF/levenshtein-words.txt" /tmp/rscgraph
python3 compare.py "$REF"
python3 render.py
```

The measurement commands replace rs.json and comparisons.json.
Run only render.py to keep the recorded timings and regenerate both MP4s.

Recorded on Linux x86-64, Intel Core Ultra 7 155H, the RuneScript source in this checkout,
Node 26.15.0, Bun 1.4.5, PHP 8.5.13 and Python 3.14.10.

## Native code comparison

The earlier [three-run measurements](native-comparison.json) rotate the order of the
three RuneScript executables. Each timed call followed one warmup and returned 554,324.

| Build | Median ms |
|---|---:|
| RS-ASM with std:time before optimization | 1,584.3 |
| Direct checked array access | 709.7 |
| Direct checked array access and single-byte string comparisons | 534.8 |
| GCC C | 58.8 |
| GCC C++ | 47.5 |
| Clang C | 82.2 |
| Clang C++ | 73.1 |

GCC 16.2.1 and Clang 23.1.5 both load bytes and 32-bit row elements directly.
GCC uses conditional moves for the minimum. Clang's C loop also uses conditional moves,
while its C++ loop includes branches. RuneScript retains checked arithmetic, null checks,
and array bounds checks. These earlier builds used 64-bit array slots. Its general string representation carries
length metadata. The two optimized operations avoid calling the runtime in common cases.
The table records each change in sequence.
They do not quantify each remaining source of overhead.

The videos use the subsequent compiler revision. It packs 32-bit integers, widens
the storage of an int64 array when a value exceeds signed 32-bit range, and passes
simple operands directly in registers. It also caches frequently read integer locals
and eligible loop bounds. The [current timings](rs.json) include these changes.

To inspect the reference loops, run these commands in the reference levenshtein directory.
The C program copies each completed row. Both C++ and RuneScript swap rows.

```sh
gcc -O3 -I../lib/c -masm=intel -S c/levenshtein.c -o gcc-lev.s
clang -O3 -I../lib/c -masm=intel -S c/levenshtein.c -o clang-lev.s
g++ -march=native -std=c++23 -O3 -Ofast -I../lib/cpp -masm=intel -S cpp/run.cpp -o gpp-lev.s
clang++ -march=native -std=c++23 -O3 -Ofast -I../lib/cpp -masm=intel -S cpp/run.cpp -o clangpp-lev.s
```

Pass `--x86` to both `measure.py` and `compare.py` for the expanded README
table. This adds the four native configurations and writes
`rs-x86.json` and `comparisons-x86.json`. Keep the original timing files
when rendering the original videos.
