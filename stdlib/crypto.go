package stdlib

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"

	"github.com/AurielSolaris/runescript/internal/types"
)

func init() {
	data := types.NewArray(types.Uint8)
	p := &Package{Path: "crypto", Qualifier: "crypto", NoJavaScript: true}
	p.add(
		fn("randomBytes", data, func(a []any) any {
			n := a[0].(int64)
			if n < 0 {
				rangeFault("byte count must be nonnegative")
			}
			b := make([]byte, int(n))
			rand.Read(b)
			return b
		}, types.Int),
		fn("randomText", types.StringT, func(_ []any) any { return rand.Text() }),
		fn("sha256", data, func(a []any) any {
			sum := sha256.Sum256(a[0].([]byte))
			return sum[:]
		}, data),
		fn("sha512", data, func(a []any) any {
			sum := sha512.Sum512(a[0].([]byte))
			return sum[:]
		}, data),
		fn("hmacSha256", data, func(a []any) any {
			return hmacSHA256(a[0].([]byte), a[1].([]byte))
		}, data, data),
		fn("verifyHmacSha256", types.BoolT, func(a []any) any {
			tag := hmacSHA256(a[0].([]byte), a[1].([]byte))
			return hmac.Equal(tag, a[2].([]byte))
		}, data, data, data),
		fn("aesGcmSeal", data, func(a []any) any {
			gcm := aesGCM(a[0].([]byte))
			return gcm.Seal(nil, nil, a[1].([]byte), a[2].([]byte))
		}, data, data, data),
		fn("aesGcmOpen", data, func(a []any) any {
			gcm := aesGCM(a[0].([]byte))
			plaintext, err := gcm.Open(nil, nil, a[1].([]byte), a[2].([]byte))
			if err != nil {
				panic(Fault{Type: "Error", Message: "ciphertext authentication failed"})
			}
			return plaintext
		}, data, data, data),
	)
	register(p)
}

func hmacSHA256(key, message []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(message)
	return mac.Sum(nil)
}

func aesGCM(key []byte) cipher.AEAD {
	block, err := aes.NewCipher(key)
	if err != nil {
		argFault("AES key must be 16, 24, or 32 bytes")
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		panic(Fault{Type: "Error", Message: err.Error()})
	}
	return gcm
}
