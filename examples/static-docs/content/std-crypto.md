---
section: "Guide"
title: "Cryptography with std:crypto"
summary: "random bytes, hashes, HMAC, and authenticated encryption."
order: 44
source: "docs/guide/50-std-crypto.md"
description: "Cryptography with std:crypto — random bytes, hashes, HMAC, and authenticated encryption."
---

`std:crypto` uses Go's standard library on the VM and the system OpenSSL
`libcrypto` through Rune libc on Linux NASM. Byte inputs and outputs use
`Array<uint8>`. Use `string.bytes(text)` from [`std:string`](std-string.html)
to encode text as UTF-8.

```runescript
package cryptoExample;

use "std:crypto";
use "std:io";
use "std:string";

protected int main() {
    Array<uint8> key = crypto.randomBytes(32);
    Array<uint8> plaintext = string.bytes("Hello, RuneScript");
    Array<uint8> ciphertext = crypto.aesGcmSeal(key, plaintext, []);
    Array<uint8> decoded = crypto.aesGcmOpen(key, ciphertext, []);
    io.stream.write(decoded);
    trace("");
    return 0;
}
```

| Call | Result |
|---|---|
| `crypto.randomBytes(count)` | Bytes from the backend's cryptographic random number generator |
| `crypto.randomText()` | Random text drawn from the RFC 4648 base32 alphabet |
| `crypto.sha256(data)`, `crypto.sha512(data)` | SHA-256 and SHA-512 digests as raw bytes |
| `crypto.hmacSha256(key, data)` | HMAC-SHA-256 tag as raw bytes |
| `crypto.verifyHmacSha256(key, data, tag)` | Whether the tag matches, using a constant-time comparison for equal-length tags |
| `crypto.aesGcmSeal(key, plaintext, associatedData)` | Authenticated ciphertext with a randomly generated nonce prepended |
| `crypto.aesGcmOpen(key, ciphertext, associatedData)` | Authenticated plaintext. Throws an `Error` if authentication fails. |

AES keys must be 16, 24, or 32 bytes. Pass the same associated data to both
AES-GCM calls, or use `[]` if none is needed. Go's
[`cipher.NewGCMWithRandomNonce`](https://pkg.go.dev/crypto/cipher#NewGCMWithRandomNonce)
defines the format shared with NASM. It stores the 12-byte nonce, ciphertext,
and 16-byte tag in that order. Use a key for at most 2³² encryptions.

To build for Linux x86 or x86-64, install the OpenSSL 3 or later development
headers and `libcrypto` for the selected architecture. For x86 on an x86-64
host, install the 32-bit library along with the multilib C toolchain.
The native linker adds `libcrypto` for programs that call `std:crypto`.
JavaScript and web builds report [`ASX-TARGET-005`](diagnostics.html#use-errors).
