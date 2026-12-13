"""Run the RuneScript benchmark with the reference word file and a local compiler."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile

words = Path(sys.argv[1]).read_text("ascii").splitlines()
compiler = sys.argv[2]
samples = {}
with tempfile.TemporaryDirectory() as work:
    js = work + "/main.mjs"
    native = work + "/native"
    for target, path in [("js", js), ("native", native)]:
        subprocess.run([compiler, "build", "--target", target, "-o", path, "main.rsc"], check=True)
    commands = {
        "RS-VM · Closure": [compiler, "run", "main.rsc"],
        "RS-VM · Register": [compiler, "run", "--register-vm", "main.rsc"],
        "RS-ASM": [native],
        "RS-JS · Bun": ["bun", js],
        "RS-JS · Node": ["node", js],
    }
    for name, command in commands.items():
        samples[name] = []
        for _ in range(3 if name == "RS-ASM" else 1):
            ns, pairs, checksum = map(int, subprocess.check_output(command + words).split())
            if ns <= 0 or pairs != 2556 or checksum != 554324:
                raise ValueError((name, ns, pairs, checksum))
            samples[name].append(ns / 1e6)
            print(name, ns / 1e6, pairs, checksum, flush=True)
Path("rs.json").write_text(json.dumps(samples, indent=2) + "\n")
