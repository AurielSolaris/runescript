# Breadth-first search benchmark

The RuneScript, Python and TypeScript implementations solve the same
[11 × 9 maze](../../examples/bfs/solve.rsc) used by the
[interactive visualizer](../../examples/bfs/main.rsc). They visit neighbors
in the supplied order, mark cells on enqueue, and reconstruct the path
through predecessors when the exit is dequeued.

Run from the repository root on Linux x86-64 with Go, Python 3, Node.js,
NASM and a glibc-targeting multilib C compiler installed.

```sh
npm ci --prefix bench
python3 bench/bfs/compare.py --repeats 10000 --warmups 2 --samples 12
```

The driver runs the VM and builds the same RuneScript source for
JavaScript and both native architectures with and without SIMD. It also
runs Python and builds TypeScript with the pinned TypeScript 1.0 RC
compiler. Both JavaScript outputs run on the same Node.js installation.
All lanes use the same flat adjacency arrays and neighbor order. For a
quick check, run:

```sh
python3 bench/bfs/compare.py --repeats 100 --warmups 1 --samples 2
```

Each process warms up twice, then measures 12 batches of 250,000 solves by
default. Timings include allocating the queue and predecessors, searching,
reconstructing the path and adding its length to a checksum. Compilation,
process startup, fixture parsing and trace collection happen outside the
timed batches. The driver checks every lane's dequeue order, predecessors,
queue sizes and paths against a reference traversal. The expected result
is 98 checked cells and a 30-move path. It prints every batch time and
the median for each implementation.
