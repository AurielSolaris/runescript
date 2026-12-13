"""Run Fibonacci(24) with the reference runner's millisecond budgets."""
import json
import math
from pathlib import Path
import subprocess
import sys
import tempfile

ref = Path(sys.argv[1]).resolve()
compiler = sys.argv[2] if len(sys.argv) > 2 else "runescript"
source = Path("main.rsc").resolve()
run_ms, warmup_ms, n = 2000, 1000, 24
results = {}

def measure(name, command):
    row = subprocess.check_output([*command, str(run_ms), str(warmup_ms), str(n)],
                                  cwd=ref, text=True).strip().split(",")
    mean, sd, low, high = map(float, row[:4])
    runs, result = map(int, row[4:])
    if not (result == 46368 and runs >= 1 and 0 < low <= mean <= high
            and math.isfinite(sd) and sd >= 0 and mean * runs >= run_ms - runs * 0.000001):
        raise ValueError((name, row))
    results[name] = dict(mean_ms=mean, stddev_ms=sd, min_ms=low, max_ms=high,
                         runs=runs, result=result)
    print(name, mean, runs, result, flush=True)

with tempfile.TemporaryDirectory() as work:
    js, native = Path(work, "main.mjs"), Path(work, "native")
    for target, path in [("js", js), ("native", native)]:
        subprocess.run([compiler, "build", "--target", target, "-o", path, source], check=True)
    for name, command in {
        "RS-VM · Closure": [compiler, "run", source],
        "RS-VM · Register": [compiler, "run", "--register-vm", source],
        "RS-ASM": [native],
        "RS-JS · Bun": ["bun", js],
        "RS-JS · Node": ["node", js],
    }.items():
        measure(name, command)
    Path("rs.json").write_text(json.dumps(results, indent=2, ensure_ascii=False) + "\n")

results.clear()
with tempfile.TemporaryDirectory() as work:
    c, cpp = Path(work, "fib-c"), Path(work, "fib-cpp")
    for command in [
        ["gcc", "-O3", "-I../lib/c", "../lib/c/benchmark.c", "c/run.c", "c/fibonacci.c", "-lm", "-o", c],
        ["g++", "-std=c++23", "-march=native", "-O3", "-Ofast", "-I../lib/cpp", "cpp/run.cpp", "-o", cpp],
        ["javac", "-d", work, "../lib/java/languages/Benchmark.java", "jvm/fibonacci.java", "jvm/run.java"],
    ]:
        subprocess.run(command, cwd=ref, check=True)
    for name, command in {
        "C": [c],
        "C++": [cpp],
        "Java": ["java", "-cp", work, "jvm.run"],
        "JavaScript · Bun": ["bun", source.with_name("run.cjs")],
        "JavaScript · Node": ["node", source.with_name("run.cjs")],
        "PHP": ["php", source.with_name("run.php")],
        "Python": ["python3", "py/run.py"],
    }.items():
        measure(name, command)
    Path("comparisons.json").write_text(json.dumps(results, indent=2, ensure_ascii=False) + "\n")
