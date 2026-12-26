"""Benchmark BFS on the visualizer's maze across RuneScript, Python, and TypeScript."""

import argparse
from collections import deque
import json
from pathlib import Path
from statistics import median
import subprocess
import sys
from tempfile import TemporaryDirectory

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(ROOT / "bench" / "tools"))
from native_lanes import native_lanes


def run(*command, cwd=HERE, data=None):
    return subprocess.run(
        command, cwd=cwd, input=data, text=True, stdout=subprocess.PIPE, check=True
    ).stdout


def reference_trace(maze):
    """Independently check the fixture, traversal, predecessors and shortest path."""
    start, goal, offsets, neighbors = map(json.loads, maze.splitlines())
    if (len(offsets), start, goal) != (100, 5, 93):
        raise ValueError("Unexpected maze dimensions or endpoints")
    if offsets[0] != 0 or offsets[-1] != len(neighbors) or any(
        end < begin for begin, end in zip(offsets, offsets[1:])
    ):
        raise ValueError("Invalid adjacency offsets")
    edges = [neighbors[begin:end] for begin, end in zip(offsets, offsets[1:])]
    for cell, neighbors in enumerate(edges):
        for neighbor in neighbors:
            distance = abs(cell % 11 - neighbor % 11) + abs(cell // 11 - neighbor // 11)
            if not 0 <= neighbor < len(edges) or distance != 1 or cell not in edges[neighbor]:
                raise ValueError(f"Invalid passage from {cell} to {neighbor}")

    queue = deque([start])
    previous = {start: start}
    order, parents, ends = [], [], [1]
    while queue:
        cell = queue.popleft()
        order.append(cell)
        parents.append(previous[cell])
        if cell != goal:
            for neighbor in edges[cell]:
                if neighbor not in previous:
                    previous[neighbor] = cell
                    queue.append(neighbor)
        ends.append(len(order) + len(queue))
        if cell == goal:
            break

    path = [goal]
    while path[-1] != start:
        path.append(previous[path[-1]])
    path.reverse()
    if len(path) != 31:
        raise ValueError(f"Expected a 30-move path, got {len(path) - 1} moves")
    return [order, parents, ends, path]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repeats", type=int, default=250_000, help="solves per batch")
    parser.add_argument("--warmups", type=int, default=2, help="discarded warm-up batches per process")
    parser.add_argument("--samples", type=int, default=12, help="measured batches per process")
    args = parser.parse_args()
    if not 1 <= args.repeats <= (2**31 - 1) // 31:
        parser.error("--repeats must be positive and keep the batch checksum within int32")
    if args.warmups < 0 or args.samples < 1 or args.warmups + args.samples >= 2**31:
        parser.error("use nonnegative warmups and a positive sample count within int32")

    tsc = ROOT / "bench" / "node_modules" / "typescript" / "bin" / "tsc"
    if not tsc.is_file():
        parser.error("install the pinned TypeScript compiler with npm ci --prefix bench")

    with TemporaryDirectory(prefix="runescript-bfs-") as tmp:
        tmp = Path(tmp)
        cli = tmp / "runescript"
        rune = tmp / "rune.mjs"
        ts = tmp / "typescript.js"
        run("go", "build", "-o", cli, "./cmd/runescript", cwd=ROOT)
        run(cli, "build", "--target", "js", "-o", rune, "main.rsc")
        native = native_lanes(cli, "main.rsc", tmp, cwd=HERE)
        run("node", tsc, "--target", "ES5", "--noImplicitAny", "--module", "commonjs",
            "--out", ts, "main.ts")

        maze = run("node", rune, "--maze")
        if any(run(*command, "--maze") != maze for command in native.values()):
            raise SystemExit("RuneScript targets exported different mazes")
        expected = reference_trace(maze)
        batch_args = tuple(map(str, (args.repeats, args.warmups, args.samples)))
        commands = [
            ("RuneScript VM", (cli, "run", "main.rsc"), None),
            ("JS", ("node", rune), None),
            *((label, command, None) for label, command in native.items()),
            ("Python", (sys.executable, HERE / "main.py"), maze),
            ("TypeScript → JS", ("node", ts), maze),
        ]
        results = []
        for name, command, data in commands:
            output = run(*command, *batch_args, data=data)
            *trace, samples = map(json.loads, output.splitlines())
            if trace != expected:
                raise SystemExit(f"{name} produced a different BFS trace")
            if len(samples) != args.samples or any(ns <= 0 for ns in samples):
                raise SystemExit(f"{name} produced invalid timings")
            results.append((name, [ns / 1_000_000 for ns in samples]))

    print(f"Verified {len(expected[0])} cell checks and {len(expected[3]) - 1} moves.")
    print(f"{args.samples} measured batches of {args.repeats:,} solves after "
          f"{args.warmups} warm-up batches per implementation.")
    for name, times in results:
        print(f"{name:17} median {median(times):9.3f} ms")
        print("  samples (ms) " + ", ".join(f"{value:.3f}" for value in times))


if __name__ == "__main__":
    try:
        main()
    except subprocess.CalledProcessError as error:
        if error.stdout:
            print(error.stdout, file=sys.stderr, end="")
        raise SystemExit(f"Command failed: {error.cmd[0]} (exit {error.returncode})") from error
