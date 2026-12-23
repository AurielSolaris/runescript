package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestNativeCrypto(t *testing.T) {
	source := write(t,
		`package test;
use "std:crypto";
use "std:io";
use "std:string";

protected int main() {
    Array<uint8> key = string.bytes("0123456789abcdef0123456789abcdef");
    Array<uint8> data = string.bytes("abc");
    Array<uint8> aad = string.bytes("metadata");
    Array<uint8> fixture = io.stream.read(4096);
    Array<uint8> opened = crypto.aesGcmOpen(key, fixture, aad);
    trace(opened.length, opened[0], (int) opened[2]);
    trace(crypto.randomBytes(0).length, crypto.randomBytes(32).length);
    trace(crypto.randomText());
    Array<uint8> tag = crypto.hmacSha256(key, data);
    trace(crypto.verifyHmacSha256(key, data, tag),
          crypto.verifyHmacSha256(key, [], tag),
          crypto.verifyHmacSha256(key, data, []));
    try { crypto.aesGcmOpen(key, fixture, []); }
    catch (Error e) { trace(e.message); }
    try { crypto.aesGcmSeal([], data, aad); }
    catch (ArgumentError e) { trace(e.message); }
    try { crypto.randomBytes(-1); }
    catch (RangeError e) { trace(e.message); }
    uint8 missing;
    Array<uint8> widened = [missing, 98, 99];
    try { crypto.sha256(widened); }
    catch (TypeError e) { trace(e.message); }
    widened[0] = 97;
    io.stream.write(crypto.sha256(widened));
    io.stream.write(crypto.sha512(data));
    io.stream.write(tag);
    io.stream.write(crypto.aesGcmSeal(key, data, aad));
    io.stream.write(crypto.aesGcmSeal(key, [], []));
    return 0;
}`)
	key, data, aad := []byte("0123456789abcdef0123456789abcdef"), []byte("abc"), []byte("metadata")
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}
	fixture := gcm.Seal(nil, nil, data, aad)
	for _, arch := range []string{"x86-64", "x86"} {
		t.Run(arch, func(t *testing.T) {
			requireNativeExecution(t, arch)
			dir := t.TempDir()
			flag := "-m64"
			if arch == "x86" {
				flag = "-m32"
			}
			probe := exec.Command("cc", flag, "-x", "c", "-", "-o", filepath.Join(dir, "probe"), "-lcrypto")
			probe.Stdin = strings.NewReader("#include <openssl/evp.h>\nint main(void) { return EVP_Q_digest(0,\"SHA256\",0,0,0,0,0); }\n")
			if out, err := probe.CombinedOutput(); err != nil {
				t.Skipf("OpenSSL 3 development library for %s unavailable: %s", arch, out)
			}

			exe := filepath.Join(dir, "crypto")
			var stderr strings.Builder
			if code := cli([]string{"build", "--target", "native", "--arch", arch, "-o", exe, source}, io.Discard, &stderr); code != 0 {
				t.Fatalf("native build exit %d: %s", code, &stderr)
			}
			cmd := exec.Command(exe)
			cmd.Stdin = bytes.NewReader(fixture)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("native crypto: %v\n%q", err, out)
			}
			lines := bytes.SplitN(out, []byte{'\n'}, 9)
			if len(lines) != 9 {
				t.Fatalf("unexpected output: %q", out)
			}
			if !regexp.MustCompile("^[A-Z2-7]{26,}$").Match(lines[2]) {
				t.Errorf("randomText = %q", lines[2])
			}
			want := "3 97 99\n0 32\ntrue false false\ncrypto.aesGcmOpen: ciphertext authentication failed\n" +
				"crypto.aesGcmSeal: AES key must be 16, 24, or 32 bytes\ncrypto.randomBytes: byte count must be nonnegative\n" +
				"operation requires a non-null value"
			got := bytes.Join(append(lines[:2:2], lines[3:8]...), []byte{'\n'})
			if string(got) != want {
				t.Fatalf("native crypto: %q\nwant: %q", got, want)
			}
			sha256sum, sha512sum := sha256.Sum256(data), sha512.Sum512(data)
			mac := hmac.New(sha256.New, key)
			mac.Write(data)
			prefix := bytes.Join([][]byte{sha256sum[:], sha512sum[:], mac.Sum(nil)}, nil)
			ciphertexts, ok := bytes.CutPrefix(lines[8], prefix)
			sealedLength := len(data) + gcm.Overhead()
			if !ok || len(ciphertexts) != sealedLength+gcm.Overhead() {
				t.Fatalf("unexpected hashes, MAC or ciphertext lengths: %x", lines[8])
			}
			plain, err := gcm.Open(nil, nil, ciphertexts[:sealedLength], aad)
			if err != nil || !bytes.Equal(plain, data) {
				t.Fatalf("Go failed to open native ciphertext: %x, %v", plain, err)
			}
			plain, err = gcm.Open(nil, nil, ciphertexts[sealedLength:], nil)
			if err != nil || len(plain) != 0 {
				t.Fatalf("Go failed to open empty native ciphertext: %x, %v", plain, err)
			}
		})
	}
}
