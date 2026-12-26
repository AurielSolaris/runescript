#!/usr/bin/env python3
"""Benchmark the r-utils against installed Linux commands and verify the work."""

import argparse
import gzip
import os
from pathlib import Path
import platform
import re
import shutil
from statistics import median
import subprocess
import sys
import tarfile
import tempfile
from time import perf_counter_ns
import zipfile
from dataclasses import dataclass
from typing import Callable

ROOT = Path(__file__).resolve().parents[2]
SUITE = ROOT / "examples" / "r-utils"
sys.path.insert(0, str(ROOT / "bench" / "tools"))
from native_lanes import native_lanes

ENV = dict(os.environ, LC_ALL="C", NO_COLOR="1")
DATA = b"".join(
    f"{(index * 7919) % 10007:05d},group-{index % 13:02d},"
    f"{'needle' if index % 11 == 0 else 'sample'}\n".encode()
    for index in range(4096)
)
PAYLOAD = DATA + b"\0\xff\r\n" * 64
UNIT = 1024 * 1024
MIB_DATA = (PAYLOAD * (8 * UNIT // len(PAYLOAD) + 1))[: 8 * UNIT]


@dataclass(frozen=True)
class Case:
    applet: str
    description: str
    args: tuple[str, ...]
    stock_args: tuple[str, ...] | None = None
    input: bytes | None = None
    status: int = 0
    prepare: Callable[[Path], None] = lambda _: None
    observe: Callable[[Path, bytes], object] = lambda _, out: out
    native: bool = False


def run(argv, *, directory, input_data=None):
    return subprocess.run(
        argv, cwd=directory, input=input_data if input_data is not None else b"",
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=ENV, check=False,
    )


def checked(argv, directory):
    result = run(argv, directory=directory)
    if result.returncode != 0:
        raise RuntimeError(f"{' '.join(map(str, argv))}\n{result.stderr.decode(errors='replace')}")
    return result.stdout


def listed(_, output):
    return sorted(output.splitlines())


def copy_result(path, _):
    return (path / "copied").read_bytes()


def rename_input(path):
    (path / "moveme").write_bytes(PAYLOAD)


def rename_result(path, _):
    return (path / "moveme").exists(), (path / "copied").read_bytes()


def delete_input(path):
    (path / "to-delete").mkdir()
    (path / "to-delete" / "file").write_bytes(PAYLOAD)


def delete_result(path, _):
    return (path / "to-delete").exists()


def chmod_input(path):
    (path / "permissions").write_text("test\n")
    (path / "permissions").chmod(0o644)


def chmod_result(path, _):
    return (path / "permissions").stat().st_mode & 0o777


def disk_total(_, output):
    return int(output.splitlines()[1].split()[1])


def disk_usage(_, output):
    return int(output.split()[0])


def memory_totals(_, output):
    lines = output.splitlines()
    return int(lines[1].split()[1]), int(lines[2].split()[1])


def process_list(_, output):
    # Processes may start and exit during the benchmark. The runner must
    # appear in both tools' all-process listing.
    pid = str(os.getpid()).encode()
    return any(line.split()[:1] == [pid] for line in output.splitlines()[1:])


def tar_result(path, _):
    with tarfile.open(path / "new.tar.gz") as archive:
        return {item.name: archive.extractfile(item).read() for item in archive if item.isfile()}


def zip_result(path, _):
    with zipfile.ZipFile(path / "new.zip") as archive:
        return {name: archive.read(name) for name in archive.namelist()}


def unzip_input(path):
    shutil.rmtree(path / "extracted", ignore_errors=True)


def unzip_result(path, _):
    return (path / "extracted" / "records").read_bytes()


def decoded(codec):
    def observer(path, output):
        if codec == "gzip":
            return gzip.decompress(output)
        result = run([find_tool(codec), "-dc"], directory=path, input_data=output)
        if result.returncode != 0:
            raise RuntimeError(f"{codec} could not decode the benchmark output: {result.stderr!r}")
        return result.stdout
    return observer


CASES = [
    Case("awk", "Select and print two fields", ("-F,", "/needle/ {print NR, $1}", "records")),
    Case("bzip2", "Compress 4,096 records", ("-c", "records"), observe=decoded("bzip2")),
    Case("cat", "Copy 8 MiB to a pipe", ("large",), native=True),
    Case("chmod", "Set octal mode", ("640", "permissions"), prepare=chmod_input, observe=chmod_result),
    Case("cmp", "Compare 8 MiB equal files", ("-s", "large", "large-copy"), native=True),
    Case("cp", "Copy 8 MiB to a file", ("large", "copied"), observe=copy_result),
    Case("cut", "Select comma-separated fields", ("-d,", "-f1,3", "records")),
    Case("df", "Report filesystem capacity", ("-k", "."), observe=disk_total),
    Case("diff", "Compare 4,096 lines with one edit", ("records", "changed"), status=1),
    Case("du", "Calculate apparent size of 128 files", ("-sb", "tree"), observe=disk_usage),
    Case("file", "Identify ASCII using MIME type", ("-bi", "plain"), ("-b", "--mime-type", "plain"), observe=lambda _, out: out.strip().split(b";")[0]),
    Case("find", "Find matching names in a tree", ("tree", "-name", "*.txt", "-type", "f"), observe=listed),
    Case("free", "Report physical and swap totals", ("-k",), observe=memory_totals),
    Case("grep", "Find fixed-string matches", ("-Fn", "needle", "records")),
    Case("gzip", "Compress 4,096 records", ("-c", "records"), observe=decoded("gzip")),
    Case("head", "Take the first 256 lines", ("-n", "256", "records"), native=True),
    Case("kill", "Look up signal 15", ("-l", "15")),
    Case("ls", "List 128 entries", ("-1", "tree")),
    Case("mv", "Rename a file", ("moveme", "copied"), prepare=rename_input, observe=rename_result),
    Case("ps", "List all current processes", ("-e",), observe=process_list),
    Case("rg", "Find fixed-string matches", ("-Fnh", "needle", "records"),
         ("-Fn", "--no-filename", "needle", "records")),
    Case("rm", "Remove a temporary directory", ("-r", "to-delete"), prepare=delete_input, observe=delete_result),
    Case("sed", "Substitute a string globally", ("s/needle/found/g", "records")),
    Case("sort", "Sort 4,096 records", ("records",)),
    Case("tail", "Take the final 256 lines", ("-n", "256", "records")),
    Case("tar", "Create a gzip-compressed tar", ("-czf", "new.tar.gz", "records", "changed"), observe=tar_result),
    Case("uniq", "Count consecutive duplicates", ("-c", "duplicates")),
    Case("unzip", "Extract a ZIP file", ("-q", "existing.zip", "-d", "extracted"),
         prepare=unzip_input, observe=unzip_result),
    Case("wc", "Count lines, words and bytes", ("records",), observe=lambda _, out: out.split()),
    Case("xargs", "Batch 128 NUL-delimited arguments", ("-0", "-n16", "/usr/bin/printf", "%s\n"),
         input=b"".join(f"item-{index:03d}\0".encode() for index in range(128))),
    Case("xz", "Compress 4,096 records", ("-c", "records"), observe=decoded("xz")),
    Case("zip", "Create a ZIP file", ("-q", "new.zip", "records", "changed"),
         prepare=lambda path: (path / "new.zip").unlink(missing_ok=True), observe=zip_result),
    Case("zstd", "Compress 4,096 records", ("-qc", "records"), observe=decoded("zstd")),
]


def find_tool(name):
    system = Path("/usr/bin") / name
    if system.is_file():
        return str(system)
    return shutil.which(name)


def setup(path):
    (path / "records").write_bytes(DATA)
    (path / "plain").write_text("A simple text fixture with no field separators.\n")
    changed = DATA.splitlines(keepends=True)
    changed[2048] = b"changed,record,here\n"
    (path / "changed").write_bytes(b"".join(changed))
    (path / "large").write_bytes(MIB_DATA)
    (path / "large-copy").write_bytes(MIB_DATA)
    (path / "duplicates").write_bytes(
        b"".join((f"{index:05d}\n".encode()) * (index % 5 + 1) for index in range(1024))
    )
    (path / "tree").mkdir()
    for index in range(128):
        suffix = "txt" if index % 2 == 0 else "dat"
        (path / "tree" / f"entry-{index:03d}.{suffix}").write_bytes(b"text\n")
    with zipfile.ZipFile(path / "existing.zip", "w", compression=zipfile.ZIP_DEFLATED) as archive:
        archive.writestr("records", DATA)


def trial(case, argv, directory):
    case.prepare(directory)
    start = perf_counter_ns()
    result = run(argv, directory=directory, input_data=case.input)
    elapsed = (perf_counter_ns() - start) / 1_000_000
    if result.returncode != case.status:
        raise RuntimeError(f"{' '.join(map(str, argv))} exited {result.returncode}; "
                           f"expected {case.status}: {result.stderr.decode(errors='replace')}")
    return elapsed, case.observe(directory, result.stdout)


def verify_codec(case, stock, vm, directory):
    compressed = checked([stock, "-c", "records"], directory)
    result = run([*vm, "-dc"], directory=directory, input_data=compressed)
    if result.returncode != 0 or result.stdout != DATA:
        raise RuntimeError(f"r-{case.applet} could not decode {stock} output: {result.stderr!r}")


def portable_helper(directory):
    # The native-capable applets do not use Input.record or its rune.unix import.
    source = (SUITE / "cli.rsc").read_text().replace('use "rune.unix";\n', "")
    source, count = re.subn(
        r"(?ms)^    public Array<uint8> record\(uint8 separator\) \{\n.*?^    \}\n",
        "", source,
    )
    if count != 1:
        raise RuntimeError("unable to prepare the portable applet helper")
    (directory / "cli.rsc").write_text(source)


def benchmark(runescript, directory, runs, selected, x86):
    lanes = ["RuneScript VM", "JS", "ASM x64", "ASM x32",
             "ASM x64 (with SIMD)", "ASM x32 (with SIMD)", "Installed"] if x86 else ["RuneScript VM", "ASM x64", "Installed"]
    print("| Applet | Workload | " + " | ".join(lanes) + " |")
    print("|---|---|" + "---:|" * len(lanes))
    for case in CASES:
        if selected and case.applet not in selected:
            continue
        stock = find_tool(case.applet)
        if stock is None:
            print(f"| `r-{case.applet}` | {case.description} | " + "— | " * (len(lanes) - 1) + "unavailable |", flush=True)
            continue
        script = SUITE / f"r-{case.applet}.rsc"
        vm = [runescript, "run", "--module-dir", str(SUITE), str(script)]
        actual = [stock, *(case.stock_args if case.stock_args is not None else case.args)]
        commands = {"RuneScript VM": [*vm, *case.args], "Installed": actual}
        if case.native and x86:
            applet = directory / case.applet
            applet.mkdir()
            portable_helper(applet)
            shutil.copy(SUITE / "limits.rsc", applet)
            source = applet / script.name
            shutil.copy(script, source)
            js = applet / "main.mjs"
            checked([runescript, "build", "--target", "js", "-o", js, source], applet)
            vm = [runescript, "run", "--module-dir", applet, source]
            commands["RuneScript VM"] = [*vm, *case.args]
            commands["JS"] = ["node", js, *case.args]
            commands.update({name: [*argv, *case.args]
                             for name, argv in native_lanes(runescript, source, applet, cwd=applet).items()})
        elif case.native:
            binary = directory / f"native-{case.applet}"
            checked([runescript, "build", "--target", "native", "-o", str(binary), str(script)], SUITE)
            commands["ASM x64"] = [str(binary), *case.args]
        if case.applet in {"bzip2", "gzip", "xz", "zstd"}:
            verify_codec(case, stock, vm, directory)
        expected = trial(case, actual, directory)[1]
        samples = {key: [] for key in commands}
        for iteration in range(runs + 1):
            # Interleave execution targets and rotate the order each round.
            ordered = list(commands)
            offset = iteration % len(ordered)
            for key in ordered[offset:] + ordered[:offset]:
                elapsed, output = trial(case, commands[key], directory)
                if output != expected:
                    raise RuntimeError(f"r-{case.applet} {key} output differed from {stock}: "
                                       f"{repr(output)[:250]} != {repr(expected)[:250]}")
                if iteration > 0:
                    samples[key].append(elapsed)
        cells = [f"{median(samples[lane]):.2f}" if lane in samples else "—" for lane in lanes]
        print(f"| `r-{case.applet}` | {case.description} | " + " | ".join(cells) + " |", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--runescript", type=Path, help="use an existing CLI build")
    parser.add_argument("--runs", type=int, default=5, help="timed repetitions per target")
    parser.add_argument("--x86", action="store_true", help="include JS and all four native builds for cat, cmp, and head")
    parser.add_argument("applets", nargs="*", metavar="APPLET")
    args = parser.parse_args()
    unknown = set(args.applets) - {case.applet for case in CASES}
    if unknown:
        parser.error("unknown applets: " + ", ".join(sorted(unknown)))
    if args.runs < 1:
        parser.error("--runs must be positive")
    print(f"Linux {platform.release()} on {platform.machine()}. Median of {args.runs} runs.\n")
    with tempfile.TemporaryDirectory(prefix="r-utils-bench-") as work:
        directory = Path(work)
        setup(directory)
        if args.runescript:
            runescript = str(args.runescript.resolve())
        else:
            runescript = str(directory / "runescript")
            checked(["go", "build", "-o", runescript, "./cmd/runescript"], ROOT)
        benchmark(runescript, directory, args.runs, set(args.applets), args.x86)


if __name__ == "__main__":
    main()
