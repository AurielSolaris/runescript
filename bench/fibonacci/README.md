# Recursive Fibonacci

The videos use `fibonacci(24)`, matching the A02 small input. The result is
46,368. Each invocation expands to 150,049 calls under naïve recursion.

The existing A02 fixture remains a one-argument correctness benchmark.
This runner accepts the reference timing arguments.

```sh
runescript run main.rsc 2000 1000 24
```

The arguments are measurement milliseconds, warmup milliseconds and n.
A zero budget skips the corresponding phase. Each phase accumulates the
duration of complete calls and may exceed its budget. Output is one CSV row
with mean, population standard deviation, minimum, maximum (all in milliseconds),
timed call count and final Fibonacci value. The reference runners use their own
standard deviation conventions. The videos compare mean time per call.

The function returns n for n below two. Every other invocation makes two
recursive calls. The runner supplies no compiler hints or memoization.
RuneScript uses a signed 32-bit input and a signed 64-bit result because
F(47) is 2,971,215,073. Generated JavaScript uses BigInt for the result.
At n = 24 all results fit the reference C program's signed 32-bit type.

## Reproduce

From this directory, set REF to the absolute path of the [pinned reference suite](https://github.com/bddicken/languages/tree/48fce55eef1aab3d88cbc969ae0824d6fca31fcc/fibonacci)
directory. Run the following commands with RuneScript on PATH.

```sh
python3 measure.py "$REF"
python3 ../tools/render_race.py
```

The driver builds the native and JavaScript targets once, then runs all five
RuneScript configurations and seven comparison configurations sequentially.
C, C++, Java and Python come from the pinned repository. JavaScript and PHP
use the local three-argument runners because the upstream legacy programs
sum several Fibonacci values. The runner checks every final result before
saving the measurements in rs.json and comparisons.json.

Only calls to fibonacci are timed. The one-second warmup and two-second
measurement budgets exclude program startup, parsing and reporting.
A single slow invocation can consume the full budget. Treat one-sample
results as observations with no estimate of run-to-run variability.

Rendering requires FFmpeg with libx264, Pillow, Fontconfig, Inter and JetBrains
Mono. The [all-language race](All-Languages.mp4) slows time by a factor of 4,000.
The [RuneScript race](RuneScript.mp4) slows time by a factor of 500. Each crossing represents
one mean call duration.

Pass `--x86` to `measure.py` to collect all four native configurations
alongside the two VM modes, generated JavaScript on Node and Bun, and the
same seven reference configurations. The expanded run writes
`rs-x86.json` and `comparisons-x86.json`. The README's current table uses
the expanded run. The videos use the original timing files.
