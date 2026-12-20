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
        print("| Example | RuneScript VM (ms) | Python (ms) | TypeScript/Node (ms) | Output |")
        print("|---|---:|---:|---:|---|")
        for source in sorted(HERE.glob("*.rsc")):
            name = source.stem
            js = tmp / (name + ".js")
            subprocess.run([str(compiler), "--target", "ES5", "--noImplicitAny", "--module", "commonjs", "--out", str(js), str(HERE / (name + ".ts"))], cwd=ROOT, check=True, stdout=subprocess.DEVNULL)
            commands = [[str(rs), "run", "--color=never", str(source)],
                        [sys.executable, str(HERE / (name + ".py"))], ["node", str(js)]]
            outputs = [normalized(run(cmd)) for cmd in commands]
            status = "match" if outputs[0] == outputs[1] == outputs[2] else "DIFFERENT INPUTS/OUTPUTS"
            times = []
            for command in commands:
                for _ in range(args.warmup):
                    run(command)
                samples = []
                for _ in range(args.runs):
                    start = time.perf_counter_ns()
                    run(command)
                    samples.append((time.perf_counter_ns() - start) / 1e6)
                times.append(statistics.median(samples))
            print("| {} | {:.3f} | {:.3f} | {:.3f} | {} |".format(name, *times, status), flush=True)


if __name__ == "__main__":
    main()
