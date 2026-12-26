#!/usr/bin/env python3
"""Compare scalar RuneScript, inline assembly, and the bulk byte runtime in r-cmp."""

import argparse
from dataclasses import replace
from pathlib import Path
from statistics import median
import subprocess
import sys
import tempfile

sys.dont_write_bytecode = True
from benchmark import CASES, ROOT, SUITE, portable_helper, setup, trial, run

CMP = next(case for case in CASES if case.applet == "cmp")
MATCH = "a[atLeft] != b[atRight]"
INLINE = """
private int32 byteDifference(uint8 left, uint8 right) {
    return asm x86_64(int32) {
        a = {(int32) left};
        b = {(int32) right};
        mov out, a;
        xor out, b;
    };
}
"""


def build(cli, source, out, arch="x86-64", simd=False):
    flags = ["--simd"] if simd else []
    subprocess.run(
        [cli, "build", "--target", "native", "--arch", arch, *flags, "-o", out, source],
        cwd=source.parent, check=True,
    )
    return [str(out)]


def check_cases(commands, work):
    data = (work / "large").read_bytes()
    (work / "mismatch-first").write_bytes(bytes([data[0] ^ 255]) + data[1:])
    (work / "mismatch-last").write_bytes(data[:-1] + bytes([data[-1] ^ 255]))
    (work / "short").write_bytes(data[:-1])
    (work / "empty").touch()
    for pair in [
        ("large", "large-copy"), ("large", "mismatch-first"),
        ("large", "mismatch-last"), ("large", "short"), ("empty", "empty"),
    ]:
        for flags in ([], ["-s"]):
            want = run([*next(iter(commands.values())), *flags, *pair], directory=work)
            for name, command in commands.items():
                got = run([*command, *flags, *pair], directory=work)
                if (got.returncode, got.stdout, got.stderr) != (want.returncode, want.stdout, want.stderr):
                    raise RuntimeError(f"{name} failed {flags + list(pair)}: {got}")
    print("10 comparison cases passed (exit status, stdout, and stderr).")


def timing(commands, work, runs, quiet):
    case = CMP if quiet else replace(CMP, args=CMP.args[1:])
    samples = {name: [] for name in commands}
    expected = None
    for round_number in range(runs + 1):
        order = list(commands)
        offset = round_number % len(order)
        for name in order[offset:] + order[:offset]:
            elapsed, output = trial(case, [*commands[name], *case.args], work)
            if expected is None:
                expected = output
            elif output != expected:
                raise RuntimeError(f"{name} output differs from the baseline")
            if round_number:
                samples[name].append(elapsed)
    mode = "quiet" if quiet else "with line tracking"
    print(f"\n8 MiB equal files, {mode} (ms)")
    print("| Implementation | Median | Min–max |")
    print("| --- | ---: | ---: |")
    for name, values in samples.items():
        print(f"| {name} | {median(values):.3f} | {min(values):.3f}–{max(values):.3f} |")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--runescript", type=Path, required=True)
    parser.add_argument("--baseline-ref", default="cf3bb88", help="revision with the original byte loop")
    parser.add_argument("--runs", type=int, default=15)
    parser.add_argument("--x86", action="store_true", help="include ELF32 scalar and SSE2 builds")
    args = parser.parse_args()
    if args.runs < 1:
        parser.error("--runs must be positive")
    cli = args.runescript.resolve()
    baseline = subprocess.check_output(
        ["git", "show", f"{args.baseline_ref}:examples/r-utils/r-cmp.rsc"], cwd=ROOT, text=True,
    )
    if baseline.count(MATCH) != 1:
        parser.error("the baseline must contain the original r-cmp byte loop")
    with tempfile.TemporaryDirectory(prefix="r-utils-inline-asm-") as directory:
        work = Path(directory)
        setup(work)
        portable_helper(work)
        source = work / "r-cmp.rsc"
        source.write_text((SUITE / source.name).read_text())
        reference = work / "original.rsc"
        reference.write_text(baseline)
        inline = work / "inline.rsc"
        inline.write_text(baseline.replace(MATCH, "byteDifference(a[atLeft], b[atRight]) != 0") + INLINE)

        js = work / "r-cmp.mjs"
        subprocess.run([cli, "build", "--target", "js", "-o", js, source], cwd=work, check=True)
        commands = {
            "Original scalar RuneScript": build(cli, reference, work / "original"),
            "Inline assembly XOR per byte": build(cli, inline, work / "inline"),
            "RuneScript VM": [str(cli), "run", str(source)],
            "RuneScript JS (Node.js)": ["node", str(js)],
            "x86-64 scalar": build(cli, source, work / "bulk-scalar"),
            "x86-64 SIMD": build(cli, source, work / "bulk-simd", simd=True),
        }
        if args.x86:
            commands["x86 scalar"] = build(cli, source, work / "bulk32-scalar", arch="x86")
            commands["x86 SSE2"] = build(cli, source, work / "bulk32-simd", arch="x86", simd=True)
        check_cases(commands, work)
        commands["GNU cmp"] = ["cmp"]
        timing(commands, work, args.runs, quiet=True)
        timing(commands, work, args.runs, quiet=False)


if __name__ == "__main__":
    main()
