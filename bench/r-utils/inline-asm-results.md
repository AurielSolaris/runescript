# RuneScript utility byte-comparison benchmark

The new `r-cmp` compares bounded byte ranges through `io.stream.commonPrefix`. When reporting differences, `io.stream.countByte` counts newlines in the matched prefix. Quiet mode skips the newline count. Both modes keep the original early exit and EOF behavior.

## Native x86-64 results

Each run compared two equal 8 MiB files from the existing r-utils benchmark fixture. Times are end-to-end executable wall times in milliseconds. Each mode had one warm-up and 15 measured runs per implementation in rotation. Compilation and fixture construction were outside the timed runs.

| Implementation | Quiet median | Quiet min–max | Line tracking median | Line tracking min–max |
| --- | ---: | ---: | ---: | ---: |
| Original scalar RuneScript | 60.653 | 52.345–109.105 | 58.198 | 52.161–63.971 |
| Inline assembly XOR per byte | 71.576 | 63.040–137.259 | 71.632 | 65.238–90.756 |
| Bulk runtime, scalar byte kernels | 15.951 | 12.017–20.589 | 18.080 | 13.574–22.865 |
| Bulk runtime, SIMD enabled | 11.857 | 8.895–14.950 | 12.749 | 9.928–15.663 |

The new SIMD-enabled runtime delivered **5.1×** the original quiet-mode throughput and **4.6×** with line tracking. Comparing only the two bulk implementations, SIMD lowered median time by **26%** in quiet mode and **29%** with line tracking. Moving the comparison into the runtime gave the largest gain. The inline XOR helper added a call per byte and was slower in both modes.

All four variants matched exit status, stdout, and stderr for equal data, first-byte and last-byte differences, early EOF, and empty files, in normal and quiet modes.

Machine and toolchain were Intel Core Ultra 7 155H, 22 available logical CPUs, Linux 7.3.9-arch1-1, Go 1.27.5, NASM 3.02, and GCC 16.2.1. All variants targeted baseline `x86-64`. The scalar runtime build defined `RUNE_SCALAR_BYTE_KERNELS` and disabled C autovectorization. The packed build used baseline SSE2 and the platform's runtime-dispatched `memcmp` for large equal ranges. Go's VM uses the standard library's CPU-dispatched byte routines and the Go runtime's default CPU scheduling. The utility compares ordered chunks sequentially.

## Utility-suite smoke test

All 33 applet workloads passed the existing five-run checks against installed commands. The applets with native builds produced these medians in that separate run.

| Applet | Go VM (ms) | Native x86-64 (ms) | Installed command (ms) |
| --- | ---: | ---: | ---: |
| `r-cat` | 80.95 | 10.25 | 4.52 |
| `r-cmp` | 115.20 | 14.41 | 5.79 |
| `r-head` | 15.46 | 1.25 | 1.23 |

The remaining 30 applets were checked in the VM. A native build sweep found existing runtime dependencies such as `unix.FileInfo`, `fs.isDir`, and `string.fromBytes` outside the NASM backend's supported operations. The new byte-range helpers accelerate `r-cmp` on both engines.

## Reproduce

```sh
go build -o /tmp/runescript ./cmd/runescript
python3 bench/r-utils/inline-asm.py --runescript /tmp/runescript --runs 15
python3 bench/r-utils/benchmark.py --runescript /tmp/runescript --runs 5
```

The comparison script takes the original byte loop from Git revision `cf3bb88` and builds each variant in a temporary directory. Use `--baseline-ref` to select another revision containing that loop. The regular suite checks all applets against their installed counterparts.

## ELF32 and ELF64 follow-up

The expanded benchmark verifies ten equal, mismatch, and EOF cases before
timing. It rotates the order of configurations for ten measured processes
after one warm-up. The fixture is two equal 8 MiB files. Times include
process startup and standard output/error capture. The Linux x86-64 host
was an Intel Core Ultra 7 155H with Node.js 26.15.0, Go 1.27.5, GCC 16.2.1,
and NASM 3.02. The ELF32 programs ran through native kernel compatibility.

| Configuration | Quiet median (min–max), ms | Line tracking median (min–max), ms |
|---|---:|---:|
| RuneScript VM | 116.185 (108.446–123.731) | 129.821 (120.256–134.085) |
| JS | 643.863 (541.901–751.339) | 685.550 (582.734–762.655) |
| ASM x64 | 20.421 (18.087–24.826) | 24.821 (22.170–34.713) |
| ASM x32 | 20.928 (16.275–26.683) | 25.096 (23.564–28.839) |
| ASM x64 (with SIMD) | 14.224 (10.514–19.376) | 16.044 (12.800–21.843) |
| ASM x32 (with SIMD) | 15.649 (12.005–17.471) | 16.383 (14.940–19.376) |
| GNU cmp | 5.249 (3.625–6.741) | 8.830 (8.030–11.252) |

Use `python3 bench/r-utils/inline-asm.py --runescript ./runescript --x86 --runs 10`
to reproduce the expanded comparison.
