#!/usr/bin/env python3
"""Measure the checked-in example programs, including process startup."""
import argparse
import pathlib
import statistics
import subprocess
import sys
import tempfile
import time

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(ROOT / "bench" / "tools"))
from native_lanes import native_lanes


def run(command):
    return subprocess.run(command, cwd=ROOT, text=True, capture_output=True, check=True).stdout


def normalized(output):
    lines = []
    for line in output.splitlines():
        value = line.strip()
        if value.lower() in ("true", "false"):
            value = value.lower()
        else:
            try:
                value = float(value)
            except ValueError:
                pass
        lines.append(value)
    return lines


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--runs", type=int, default=10)
    parser.add_argument("--warmup", type=int, default=2)
    args = parser.parse_args()
    if args.runs < 1 or args.warmup < 0:
        parser.error("--runs must be positive and --warmup nonnegative")
    compiler = ROOT / "bench/node_modules/.bin/tsc"
    if not compiler.exists():
        parser.error("TypeScript compiler missing; run npm install in bench/")
    with tempfile.TemporaryDirectory(prefix="runescript-leetcode-") as tmp:
        tmp = pathlib.Path(tmp)
        rs = tmp / "runescript"
        subprocess.run(["go", "build", "-o", str(rs), "./cmd/runescript"], cwd=ROOT, check=True)
        print("| Example | RuneScript VM | JS | ASM x64 | ASM x32 | ASM x64 (with SIMD) | ASM x32 (with SIMD) | Python | TypeScript/Node | Output |")
        print("|---|" + "---:|" * 8 + "---|")
        for source in sorted(HERE.glob("*.rsc")):
            name = source.stem
            js = tmp / (name + ".js")
            subprocess.run([str(compiler), "--target", "ES5", "--noImplicitAny", "--module", "commonjs", "--out", str(js), str(HERE / (name + ".ts"))], cwd=ROOT, check=True, stdout=subprocess.DEVNULL)
            rune_js = tmp / (name + ".mjs")
            run([rs, "build", "--target", "js", "-o", rune_js, source])
            native_dir = tmp / name
            native_dir.mkdir()
            native = native_lanes(rs, source, native_dir, cwd=ROOT, allow_unsupported=True)
            commands = [[rs, "run", "--color=never", source], ["node", rune_js], *native.values(),
                        [sys.executable, HERE / (name + ".py")], ["node", js]]
            outputs = [normalized(run(cmd)) for cmd in commands if cmd is not None]
            if any(out != outputs[0] for out in outputs):
                raise RuntimeError(f"{name} produced different output")
            times = []
            for command in commands:
                if command is None:
                    times.append("—")
                    continue
                for _ in range(args.warmup):
                    run(command)
                samples = []
                for _ in range(args.runs):
                    start = time.perf_counter_ns()
                    run(command)
                    samples.append((time.perf_counter_ns() - start) / 1e6)
                times.append(f"{statistics.median(samples):.3f}")
            print("| " + " | ".join([name, *times, "match"]) + " |", flush=True)


if __name__ == "__main__":
    main()
