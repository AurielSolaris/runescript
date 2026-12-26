"""Build the same RuneScript benchmark for each Linux NASM configuration."""

from pathlib import Path
import subprocess
import sys


def native_lanes(cli, source, directory, *, cwd, allow_unsupported=False):
    commands = {}
    for label, arch, simd in (
        ("ASM x64", "x86-64", False),
        ("ASM x32", "x86", False),
        ("ASM x64 (with SIMD)", "x86-64", True),
        ("ASM x32 (with SIMD)", "x86", True),
    ):
        out = Path(directory) / (arch + ("-simd" if simd else ""))
        flags = ["--simd"] if simd else []
        result = subprocess.run(
            [cli, "build", "--target", "native", "--arch", arch, *flags, "-o", out, source],
            cwd=cwd, capture_output=True, text=True,
        )
        if result.returncode:
            if not allow_unsupported or not result.stderr.startswith(
                ("runescript: NASM target, function ", "runescript: NASM x86, function ")
            ):
                raise RuntimeError(result.stderr.strip())
            print(f"{source} {label} unavailable: {result.stderr.strip()}", file=sys.stderr)
            commands[label] = None
        else:
            commands[label] = [out]
    return commands
