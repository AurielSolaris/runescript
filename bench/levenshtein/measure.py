"""Run the RuneScript benchmark with the reference word file and a local compiler."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "tools"))
from native_lanes import native_lanes

x86 = "--x86" in sys.argv
if x86:
    sys.argv.remove("--x86")

words = Path(sys.argv[1]).read_text("ascii").splitlines()
compiler = sys.argv[2]
samples = {}
with tempfile.TemporaryDirectory() as work:
    js = Path(work, "main.mjs")
    subprocess.run([compiler, "build", "--target", "js", "-o", js, "main.rsc"], check=True)
    commands = {
        "RS-VM · Closure": [compiler, "run", "main.rsc"],
        "RS-VM · Register": [compiler, "run", "--register-vm", "main.rsc"],
        "RS-JS · Bun": ["bun", js],
        "RS-JS · Node": ["node", js],
    }
    if x86:
        commands.update(native_lanes(compiler, "main.rsc", work, cwd=Path.cwd()))
    else:
        native = Path(work, "native")
        subprocess.run([compiler, "build", "--target", "native", "-o", native, "main.rsc"], check=True)
        commands["RS-ASM"] = [native]
    for name, command in commands.items():
        samples[name] = []
        for _ in range(3 if name.startswith(("RS-ASM", "ASM")) else 1):
            ns, pairs, checksum = map(int, subprocess.check_output(command + words).split())
            if ns <= 0 or pairs != 2556 or checksum != 554324:
                raise ValueError((name, ns, pairs, checksum))
            samples[name].append(ns / 1e6)
            print(name, ns / 1e6, pairs, checksum, flush=True)
Path("rs-x86.json" if x86 else "rs.json").write_text(json.dumps(samples, indent=2) + "\n")
