# Rune libc benchmarks

From the repository root on Linux x86-64, run the following on a CPU
available to your process. Substitute another logical CPU for 2 if needed.

```sh
taskset -c 2 sh bench/libc/run.sh
cc -O2 -march=native -I. bench/libc/memory.c -o /tmp/rs-bench-libc
taskset -c 2 /tmp/rs-bench-libc 8 32 128 512
```

## Allocation and numbers

The [driver](runtime.cpp) calls all three implementations through the
same function-pointer interface. It builds [Rune libc](rune.c) and
libstdc++ with GCC/G++ 16.2.1 at `-O3 -march=native -ffp-contract=off`
and the [Rust lane](rust.rs) with rustc 1.100.1 at optimization level 3
and `target-cpu=native`. These measurements used Linux x86-64, glibc 2.44
and an Intel Core Ultra 7 155H. The reference implementations use C++
`to_chars` and `from_chars`, Rust `write!` to a fixed buffer and Rust
`str::parse`. Rust receives known ASCII, without UTF-8 validation overhead.
All three use caller-owned buffers for formatting.

Each process uses a deterministic seed of 42, with 43 for the scientific
input set. Each sample repeats 1,024 inputs 128 times. After one warmup
sample, the harness takes nine measurements with rotating lane order
and prints median nanoseconds per operation. The README reports the
median across [run 1](measurements/runtime-1.csv), [run 2](measurements/runtime-2.csv)
and [run 3](measurements/runtime-3.csv). Startup and input generation are excluded.

- Allocation batches hold 128 objects of 16–512 bytes. The harness writes
  and reads the first byte, then frees in allocation order. A single
  operation includes allocation and release. The Rune pool is single-threaded.
  C++ uses global new/delete, and Rust uses the default global allocator.
  Results exclude GC and do not measure concurrent workloads.
- Integer inputs span the signed 64-bit range. All outputs must equal C++
  decimal output byte for byte.
- Short inputs use integer thousandths in the range ±1,000,000. Mixed inputs
  scale random signed fractions by binary powers from −4 through 50.
  Formatting must round-trip through the C++ parser. For each parsing test,
  all lanes receive the same C++ decimal bytes and must recover the input.
- Full-range parsing uses random finite binary64 bit patterns rendered in
  scientific notation. A bit comparison also checks the sign of zero.

These timings cover only the tested distributions. The separate RuneScript
conversion tests check exact spelling against the VM, including halfway
cases, subnormals and both float widths.

## Memory

[memory.c](memory.c) compares copy, equality and unsuccessful byte search
with system libc. It uses runtime lengths, shifts the starting addresses and
validates a checksum. Paths outside Rune libc's short-buffer ranges can call
the same system functions as the comparison lane.
