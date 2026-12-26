"""Compare direct, inherited and interface dispatch across RuneScript targets."""

import argparse
from pathlib import Path
from statistics import median
import subprocess
import sys
from tempfile import TemporaryDirectory

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(ROOT / "bench" / "tools"))
from native_lanes import native_lanes


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--calls", type=int, default=100_000)
    parser.add_argument("--warmups", type=int, default=2)
    parser.add_argument("--samples", type=int, default=12)
    args = parser.parse_args()
    if not 1 <= args.calls <= 2**31 - 2 or args.warmups < 0 or args.samples < 1:
        parser.error("use a positive int32 call count and sample count, and nonnegative warmups")
    if args.warmups + args.samples > 2**31 - 3:
        parser.error("too many batches")

    params = tuple(map(str, (args.calls, args.warmups, args.samples)))
    expected = args.calls * (args.calls + 3) // 2
    with TemporaryDirectory(prefix="runescript-dispatch-") as directory:
        cli = Path(directory) / "runescript"
        js = Path(directory) / "dispatch.mjs"
        subprocess.run(["go", "build", "-o", cli, "./cmd/runescript"], cwd=ROOT, check=True)
        subprocess.run([cli, "build", "--target", "js", "-o", js, "main.rsc"], cwd=HERE, check=True)
        print(f"{args.samples} batches of {args.calls:,} calls after {args.warmups} warmups per lane.")
        commands = {"RuneScript VM": [cli, "run", "main.rsc"], "JS": ["node", js]}
        commands.update(native_lanes(cli, "main.rsc", directory, cwd=HERE))
        for label, command in commands.items():
            output = subprocess.check_output([*command, *params], cwd=HERE, text=True)
            cases = [[], [], []]
            for line in output.splitlines():
                mode, elapsed, total = map(int, line.split())
                if not 0 <= mode < len(cases) or elapsed <= 0 or total != expected:
                    raise SystemExit(f"{label}: invalid sample {line!r}")
                cases[mode].append(elapsed / 1_000_000)
            for mode, timings in zip(("Direct", "Base reference", "Interface reference"), cases):
                if len(timings) != args.samples:
                    raise SystemExit(f"{label}: expected {args.samples} samples for {mode}")
                print(f"{label:17} {mode:20} {median(timings):9.3f} ms")


if __name__ == "__main__":
    main()
