import hashlib
import hmac
import http.client
import os
import sys
from time import perf_counter_ns
from urllib.parse import urlsplit

from cryptography.hazmat.primitives.ciphers.aead import AESGCM

KEY = b"0123456789abcdef0123456789abcdef"
AAD = b"benchmark"


def score(data):
    return len(data) + data[0]


def http_workload(name, url, data):
    target = urlsplit(url)
    connection = http.client.HTTPConnection(target.hostname, target.port, timeout=30)
    method = "POST" if name == "http-post-bytes" else "GET"
    body = data if method == "POST" else None
    headers = {"Content-Type": "application/octet-stream"} if body is not None else {}

    def run():
        connection.request(method, target.path, body=body, headers=headers)
        response = connection.getresponse()
        result = response.read()
        if name == "http-get-text":
            return response.status + len(result.decode("utf-8"))
        return response.status + score(result)

    return run


def workload(name, size, url):
    data = b"a" * size
    if name.startswith("http-"):
        return http_workload(name, url, data)
    if name == "random":
        return lambda: len(os.urandom(size))
    if name == "sha256":
        return lambda: score(hashlib.sha256(data).digest())
    if name == "sha512":
        return lambda: score(hashlib.sha512(data).digest())
    if name == "hmac":
        return lambda: score(hmac.digest(KEY, data, "sha256"))
    if name == "hmac-verify":
        tag = hmac.digest(KEY, data, "sha256")
        return lambda: int(hmac.compare_digest(tag, hmac.digest(KEY, data, "sha256")))
    if name == "aes-seal":
        def seal():
            nonce = os.urandom(12)
            return len(nonce + AESGCM(KEY).encrypt(nonce, data, AAD))

        return seal
    if name == "aes-open":
        nonce = os.urandom(12)
        sealed = nonce + AESGCM(KEY).encrypt(nonce, data, AAD)
        return lambda: score(AESGCM(KEY).decrypt(sealed[:12], sealed[12:], AAD))
    raise ValueError(name)


def main():
    name, size, repeats, warmups, samples, url = sys.argv[1:]
    run = workload(name, int(size), url)
    repeats, warmups, samples = map(int, (repeats, warmups, samples))
    for sample in range(warmups + samples):
        checksum = 0
        start = perf_counter_ns()
        for _ in range(repeats):
            checksum += run()
        elapsed = perf_counter_ns() - start
        if sample >= warmups:
            print(elapsed, checksum)


if __name__ == "__main__":
    main()
