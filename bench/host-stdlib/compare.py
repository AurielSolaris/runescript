"""Compare RuneScript's HTTP and crypto APIs with Python and TypeScript."""

import argparse
import csv
import hashlib
import hmac
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import os
from pathlib import Path
from statistics import median
import subprocess
import sys
from tempfile import TemporaryDirectory
from threading import Thread

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(ROOT / "bench" / "tools"))
from native_lanes import native_lanes

CASES = [
    ("http-get-text", 1_024, 800),
    ("http-get-bytes", 1_024, 800),
    ("http-get-text", 65_536, 400),
    ("http-get-bytes", 65_536, 400),
    ("http-post-bytes", 1_024, 800),
    ("random", 32, 20_000),
    ("random", 4_096, 4_000),
    ("sha256", 1_024, 8_000),
    ("sha256", 65_536, 400),
    ("sha512", 1_024, 8_000),
    ("hmac", 1_024, 6_000),
    ("hmac-verify", 1_024, 6_000),
    ("aes-seal", 1_024, 6_000),
    ("aes-open", 1_024, 6_000),
]
HTTP_BODIES = {size: b"a" * size for name, size, _ in CASES if name.startswith("http-")}
NATIVE_LANE = "RuneScript NASM"


def commands_for(cli, native, http):
    source = HERE / ("main.rsc" if http else "crypto.rsc")
    commands = {
        "RuneScript VM": [cli, "run", source],
        "RuneScript register VM": [cli, "run", "--register-vm", source],
    }
    if not http:
        commands.update(native)
    commands["Python"] = [sys.executable, HERE / "main.py"]
    commands["TypeScript / Node.js"] = ["node", "--disable-warning=MODULE_TYPELESS_PACKAGE_JSON", HERE / "main.ts"]
    return commands


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    wbufsize = 128 * 1024

    def reply(self, body):
        self.send_response_only(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        self.reply(HTTP_BODIES[int(self.path[1:])])

    def do_POST(self):
        expected = HTTP_BODIES[int(self.path[1:])]
        body = self.rfile.read(int(self.headers["Content-Length"]))
        if body != expected or self.headers.get("Content-Type") != "application/octet-stream":
            self.send_error(400, "unexpected benchmark request")
        else:
            self.reply(body)


def expected_score(name, size):
    if name == "http-get-text":
        return 200 + size
    if name.startswith("http-"):
        return 200 + size + 97
    if name == "random":
        return size
    if name == "aes-seal":
        return size + 28
    if name == "aes-open":
        return size + 97
    if name == "hmac-verify":
        return 1
    data = b"a" * size
    if name == "hmac":
        output = hmac.digest(b"0123456789abcdef0123456789abcdef", data, "sha256")
    else:
        output = hashlib.new(name, data).digest()
    return len(output) + output[0]


def measure(cli, native, port, quick):
    warmups, samples = (1, 1) if quick else (2, 3)
    env = {**os.environ, "NO_PROXY": "127.0.0.1", "no_proxy": "127.0.0.1"}
    for name, size, repeats in CASES:
        commands = commands_for(cli, native, name.startswith("http-"))
        names = list(commands)
        repeats = 3 if quick else repeats
        expected = expected_score(name, size) * repeats
        timings = {lane: [] for lane in names}
        rows = []
        print(f"Measuring {name} ({size} B)", file=sys.stderr, flush=True)
        for round_index in range(1 if quick else len(names)):
            order = names[round_index:] + names[:round_index]
            args = (name, str(size), str(repeats), str(warmups), str(samples),
                    f"http://127.0.0.1:{port}/{size}")
            for lane in order:
                result = subprocess.run([*commands[lane], *args], cwd=HERE, check=True, capture_output=True,
                                        text=True, timeout=120, env=env)
                lines = result.stdout.splitlines()
                if len(lines) != samples:
                    raise ValueError(f"{lane} {name}: expected {samples} samples, got {result.stdout!r}")
                for sample, line in enumerate(lines, 1):
                    elapsed, checksum = map(int, line.split())
                    if elapsed <= 0 or checksum != expected:
                        raise ValueError(f"{lane} {name}: invalid sample {line!r}, expected checksum {expected}")
                    timings[lane].append(elapsed / repeats / 1_000)
                    rows.append((name, size, lane, round_index + 1, sample, repeats, elapsed, checksum))
        yield name, size, repeats, timings, rows


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cli", type=Path, help="use an existing RuneScript CLI")
    parser.add_argument("--native", action="store_true", help="include Linux x86-64 NASM for crypto")
    parser.add_argument("--x86", action="store_true", help="include all four NASM configurations for crypto")
    parser.add_argument("--quick", action="store_true", help="verify every workload with short batches")
    parser.add_argument("--csv", type=Path, help="write the raw samples to a CSV file")
    args = parser.parse_args()

    with TemporaryDirectory(prefix="runescript-host-stdlib-") as folder:
        if args.cli:
            cli = args.cli.resolve()
        else:
            cli = Path(folder) / "runescript"
            subprocess.run(["go", "build", "-o", cli, "./cmd/runescript"], cwd=ROOT, check=True)
        native = {}
        if args.x86:
            native = native_lanes(cli, "crypto.rsc", folder, cwd=HERE)
        elif args.native:
            binary = Path(folder) / "crypto-native"
            subprocess.run([cli, "build", "--target", "native", "-o", binary, "crypto.rsc"], cwd=HERE, check=True)
            native[NATIVE_LANE] = [binary]
        lanes = list(commands_for(cli, native, False))
        if args.x86:
            lanes.insert(1, "JS")
        with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as server:
            thread = Thread(target=server.serve_forever, daemon=True)
            thread.start()
            try:
                print("| Workload | Bytes | Ops/batch | " + " | ".join(lanes) + " |", flush=True)
                print("|---|---:|---:|" + "---:|" * len(lanes), flush=True)
                raw = []
                for name, size, repeats, timings, rows in measure(cli, native, server.server_port, args.quick):
                    raw.extend(rows)
                    values = " | ".join(f"{median(timings[lane]):.2f}" if lane in timings else "—" for lane in lanes)
                    print(f"| {name} | {size:,} | {repeats:,} | {values} |")
            finally:
                server.shutdown()
                thread.join()

    if args.csv:
        args.csv.parent.mkdir(parents=True, exist_ok=True)
        with args.csv.open("w", newline="") as out:
            writer = csv.writer(out)
            writer.writerow(("workload", "bytes", "implementation", "round", "sample", "operations", "elapsed_ns", "checksum"))
            writer.writerows(raw)


if __name__ == "__main__":
    try:
        main()
    except subprocess.CalledProcessError as error:
        if error.stderr:
            print(error.stderr, file=sys.stderr, end="")
        raise SystemExit(f"Command failed: {error.cmd[0]} (exit {error.returncode})") from error
