---
section: "Guide"
title: "Cryptography with std:crypto"
summary: "random bytes, hashes, HMAC, and authenticated encryption."
order: 44
source: "docs/guide/50-std-crypto.md"
description: "Cryptography with std:crypto — random bytes, hashes, HMAC, and authenticated encryption."
---

`std:crypto` delegates cryptographic operations to Go's standard library.
Byte inputs and outputs use `Array<uint8>`. Use `string.bytes(text)` from
[`std:string`](std-string.html) to encode text as UTF-8.

```runescript
package cryptoExample;

use "std:crypto";
use "std:string";

protected int main() {
    Array<uint8> key = crypto.randomBytes(32);
    Array<uint8> plaintext = string.bytes("Hello, RuneScript");
    Array<uint8> ciphertext = crypto.aesGcmSeal(key, plaintext, []);
    Array<uint8> decoded = crypto.aesGcmOpen(key, ciphertext, []);
    trace(string.fromBytes(decoded));
    return 0;
}
```

| Call | Result |
|---|---|
| `crypto.randomBytes(count)` | Random bytes from [Go's `crypto/rand`](https://pkg.go.dev/crypto/rand#Read) |
| `crypto.randomText()` | A random base32 string from [Go's `crypto/rand.Text`](https://pkg.go.dev/crypto/rand#Text) |
| `crypto.sha256(data)`, `crypto.sha512(data)` | SHA-256 and SHA-512 digests as raw bytes |
| `crypto.hmacSha256(key, data)` | HMAC-SHA-256 tag as raw bytes |
| `crypto.verifyHmacSha256(key, data, tag)` | Whether the tag matches, using [Go's `hmac.Equal`](https://pkg.go.dev/crypto/hmac#Equal) |
| `crypto.aesGcmSeal(key, plaintext, associatedData)` | Authenticated ciphertext with a Go-generated nonce prepended |
| `crypto.aesGcmOpen(key, ciphertext, associatedData)` | Authenticated plaintext. Throws an `Error` if authentication fails. |

AES keys must be 16, 24, or 32 bytes. Pass the same associated data to both
AES-GCM calls, or use `[]` if none is needed. Go's
[`cipher.NewGCMWithRandomNonce`](https://pkg.go.dev/crypto/cipher#NewGCMWithRandomNonce)
adds a 12-byte nonce and a 16-byte tag. Use a key for at most 2³² encryptions.

Calls require the Go VM. JavaScript and web builds report
[`ASX-TARGET-005`](diagnostics.html#use-errors), and NASM does
not implement this package.
