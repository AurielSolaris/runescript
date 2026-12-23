# HTTP and cryptography benchmarks

From the repository root, run the comparison with Go, Python with
[cryptography](https://pypi.org/project/cryptography/), and Node.js 26 on
`PATH`. Node runs the TypeScript source using its type-stripping support.

```sh
python3 bench/host-stdlib/compare.py --csv bench/results/host-stdlib.csv
```

Use `--quick` for a checksum smoke test or `--cli /path/to/runescript` to reuse a CLI.
The harness starts an HTTP server on an ephemeral port bound to `127.0.0.1`.

Each workload runs on the default RuneScript VM, the experimental register VM,
Python, and TypeScript on Node.js. The four lanes run serially, with each lane
going first once. Each round uses a fresh process and discards two warm-up
batches before measuring three batches, for 12 samples per lane. The timer
starts after process startup and fixture construction. Each sample times the
complete operation and a checksum reduction.

HTTP uses Go's `net/http`, Python's `http.client`, and Node's `node:http`.
Requests use HTTP/1.1 keep-alive with one request in flight at a time. GETs read
the same ASCII payload at 1 KiB and 64 KiB, each as decoded text and as bytes.
POSTs upload and read back 1 KiB of bytes. Every request uses plain HTTP over
loopback and includes response materialization.

Crypto uses Go's standard library, Python's `os`, `hashlib`, `hmac`, and
`cryptography`, and Node's `node:crypto`. AES-GCM uses a 256-bit key and
fresh per-call cipher setup. Sealing includes a fresh nonce and returns the
nonce, ciphertext, and authentication tag. Opening authenticates a fixture
prepared before timing. The benchmark uses inputs already available as byte
arrays or buffers. RuneScript's per-call conversion between VM arrays and Go
byte slices is included.

## Results

Median microseconds per operation, lower is better. Measured on an Intel
Core Ultra 7 155H running Linux x86-64, with RuneScript commit `e89e089`
built using Go 1.27.5-X:nodwarf5, Python 3.14.10 with cryptography
51.0.1, and Node.js 26.15.0.

| Workload | Bytes | Ops/batch | RuneScript VM | RuneScript register VM | Python | TypeScript / Node.js |
|---|---:|---:|---:|---:|---:|---:|
| http-get-text | 1,024 | 800 | 103.00 | 99.17 | 81.14 | 95.20 |
| http-get-bytes | 1,024 | 800 | 114.59 | 114.48 | 84.71 | 106.65 |
| http-get-text | 65,536 | 400 | 267.20 | 276.94 | 106.38 | 136.38 |
| http-get-bytes | 65,536 | 400 | 766.13 | 726.53 | 94.16 | 133.11 |
| http-post-bytes | 1,024 | 800 | 139.87 | 135.53 | 103.98 | 112.87 |
| random | 32 | 20,000 | 1.18 | 1.06 | 0.19 | 1.13 |
| random | 4,096 | 4,000 | 33.02 | 31.96 | 5.75 | 2.99 |
| sha256 | 1,024 | 8,000 | 4.06 | 3.93 | 1.02 | 2.75 |
| sha256 | 65,536 | 400 | 139.21 | 151.92 | 37.83 | 41.39 |
| sha512 | 1,024 | 8,000 | 5.66 | 5.70 | 1.94 | 3.31 |
| hmac | 1,024 | 6,000 | 5.14 | 5.14 | 2.34 | 3.15 |
| hmac-verify | 1,024 | 6,000 | 4.51 | 4.07 | 1.93 | 3.18 |
| aes-seal | 1,024 | 6,000 | 11.38 | 11.51 | 1.16 | 6.13 |
| aes-open | 1,024 | 6,000 | 12.70 | 12.69 | 1.11 | 4.12 |
