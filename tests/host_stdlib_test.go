package tests

import (
	"strings"
	"testing"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/jsbuild"
	"github.com/AurielSolaris/runescript/internal/jsgen"
)

func TestCryptoInGoVM(t *testing.T) {
	src := `package app;
use "std:crypto";
use "std:string";

protected int main() {
    Array<uint8> message = string.bytes("abc");
    Array<uint8> digest = crypto.sha256(message);
    trace(digest.length, digest[0], digest[31], crypto.sha512(message).length);
    Array<uint8> key = crypto.randomBytes(32);
    Array<uint8> tag = crypto.hmacSha256(key, message);
    trace(crypto.verifyHmacSha256(key, message, tag), crypto.verifyHmacSha256(key, [], tag));
    Array<uint8> encrypted = crypto.aesGcmSeal(key, message, []);
    trace(string.fromBytes(crypto.aesGcmOpen(key, encrypted, [])));
    try {
        crypto.aesGcmOpen(key, encrypted, [1]);
        return 1;
    } catch (Error e) {
        return 0;
    }
}`
	for _, registerVM := range []bool{false, true} {
		in := driver.Memory("crypto.rsc", []byte(src))
		in.RegisterVM = registerVM
		var out strings.Builder
		code, ds, err := driver.RunInput(in, &out)
		if code != 0 || len(ds) != 0 || err != nil {
			t.Fatalf("register VM %t: exit %d, diagnostics %v, error %v", registerVM, code, ds, err)
		}
		if want := "32 186 173 64\ntrue false\nabc\n"; out.String() != want {
			t.Errorf("register VM %t: got %q, want %q", registerVM, out.String(), want)
		}
	}
}

func TestHostPackagesOnJavaScript(t *testing.T) {
	for _, src := range []string{
		`package app; use "std:http"; protected int main() { http.get("https://example.org"); return 0; }`,
		`package app; use "std:crypto" as c; protected int main() { c.randomBytes(1); return 0; }`,
		`package app; use "std:crypto"; protected int main() { Array<uint8>(int) bytes = (int n) => crypto.randomBytes(n); bytes(1); return 0; }`,
	} {
		_, ds, err := jsbuild.Build("app.rsc", []byte(src), jsgen.Options{})
		if err != nil || len(ds) != 1 || ds[0].Code != diagnostics.TargetNoJavaScript {
			t.Errorf("%s: got diagnostics %v, error %v", src, ds, err)
		}
	}
}
