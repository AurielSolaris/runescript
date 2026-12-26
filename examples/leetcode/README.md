# LeetCode examples and cross-language benchmark

The `.rsc` and `.py` files are copied from `/home/auriel/LeetaCodex`. The TypeScript files implement the same sample problems. Run from the repository root:

```sh
cd bench && npm install && cd ..
python3 examples/leetcode/benchmark.py --runs 10 --warmup 2
```

The script builds the RuneScript CLI, compiles each TypeScript file with the repository's TypeScript 0.9.7 compiler, checks output, and reports the median elapsed time. It launches a new process for every measurement: RuneScript uses `runescript run` (the VM), Python uses the current Python interpreter, and TypeScript runs its emitted JavaScript in Node. Compilation is outside the timed region, but process startup and RuneScript parsing/checking are included. These tiny samples mostly measure startup, not algorithm throughput; they are not a native ASM comparison.

Boolean and numeric formatting are normalized for the output check. All eight
examples produced matching sample output. The duplicate-set versions use
hash sets in all three languages, including RuneScript's built-in
[`Set<T>`](../../docs/guide/sets.md). For `add-numbers`, Python converts the
lists into integers, while RuneScript and TypeScript add digit by digit.

One local run used 10 measured samples and 2 warmups on Linux x86-64 with
Go 1.27.5, Python 3.14.10, Node 26.15.0, and TypeScript 0.9.7.

| Example | RuneScript VM (ms) | Python (ms) | TypeScript/Node (ms) | Output |
|---|---:|---:|---:|---|
| add-binary | 9.435 | 16.075 | 36.031 | match |
| add-numbers | 8.615 | 14.121 | 34.131 | match |
| contains-duplicate-set | 7.900 | 14.818 | 31.799 | match |
| contains-duplicate | 8.294 | 14.004 | 30.296 | match |
| count-valid-selections | 8.797 | 12.115 | 28.366 | match |
| my-atoi | 8.817 | 15.461 | 36.963 | match |
| pow | 8.582 | 14.121 | 34.078 | match |
| three-sum-closest | 8.211 | 13.587 | 30.838 | match |

The benchmark also checks generated JavaScript and the four Linux NASM
configurations. See the [current benchmark table](../../README.md#leetcode-examples-across-three-languages).
Native cells are available for examples that compile with the native
standard-library subset.
