#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -f "$work/rune.o" "$work/librust.a" "$work/runtime"; rmdir "$work"' EXIT
cc -O3 -march=native -ffp-contract=off -I. -c bench/libc/rune.c -o "$work/rune.o"
rustc -C opt-level=3 -C target-cpu=native -C panic=abort --crate-type staticlib bench/libc/rust.rs -o "$work/librust.a"
c++ -O3 -march=native -ffp-contract=off -std=c++20 bench/libc/runtime.cpp "$work/rune.o" "$work/librust.a" -ldl -pthread -o "$work/runtime"
"$work/runtime"
