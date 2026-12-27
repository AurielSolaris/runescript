package tests

import (
	"bytes"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/jsbuild"
	"github.com/AurielSolaris/runescript/internal/jsgen"
)

func TestHTTPStreamInGoVM(t *testing.T) {
	const layerSize = 17 * 1024 * 1024
	block := bytes.Repeat([]byte{42}, 64*1024)
	disconnected := make(chan string, 3)
	crossOrigin := newHTTPFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("stream followed a cross-origin redirect")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	crossOrigin.Start()
	defer crossOrigin.Close()
	registry := newHTTPFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/layer", http.StatusTemporaryRedirect)
		case "/cross":
			http.Redirect(w, r, crossOrigin.URL, http.StatusTemporaryRedirect)
		case "/layer":
			if r.Header.Get("Authorization") != "Bearer fixture" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.Header.Get("Accept-Encoding") != "" {
				t.Error("stream requested transparent compression")
			}
			w.Header().Set("Content-Length", strconv.Itoa(layerSize))
			w.Header().Add("X-Layer", "fixture")
			w.Header().Add("X-Layer", "second")
			for remaining := layerSize; remaining > 0; remaining -= len(block) {
				if _, err := w.Write(block); err != nil {
					return
				}
			}
		case "/cancel", "/timeout", "/cleanup":
			w.Header().Set("X-Layer", "pending")
			w.Header().Set("Content-Length", "1")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			disconnected <- r.URL.Path
		default:
			http.NotFound(w, r)
		}
	}))
	registry.StartTLS()
	defer registry.Close()

	src := `package app;
use "std:http";
use "std:process";

protected int main() {
    Array<string> args = process.args();
    string registry = args[0];
    http.StreamOptions options = http.streamOptions();
    http.addRootCA(options, args[1]);
    Array<Array<string>> headers = [["Authorization", "Bearer fixture"]];
    Array<Array<string>> emptyHeaders = [];

    http.StreamResponse redirect = http.open("GET", registry + "/redirect", headers, "", options);
    if (http.status(redirect) != 307 || http.header(redirect, "Location") != "/layer") {
        return 1;
    }
    http.close(redirect);
    http.setFollowSameOriginRedirects(options, true);
    http.StreamResponse cross = http.open("GET", registry + "/cross", headers, "", options);
    if (http.status(cross) != 307) {
        return 2;
    }
    http.close(cross);

    http.StreamResponse layer = http.open("GET", registry + "/redirect", headers, "", options);
    if (http.status(layer) != 200 || http.headerValues(layer, "x-layer").length != 2) {
        return 3;
    }
    int64 total = 0;
    Array<uint8> chunk = http.read(layer, 32768);
    while (chunk.length != 0) {
        if (chunk.length > 32768 || chunk[0] != 42) {
            return 4;
        }
        total += (int64) chunk.length;
        chunk = http.read(layer, 32768);
    }
    if (http.read(layer, 32768).length != 0) {
        return 5;
    }
    trace(total);

    http.StreamResponse cancel = http.open("GET", registry + "/cancel", emptyHeaders, "", options);
    if (http.header(cancel, "X-Layer") != "pending") {
        return 6;
    }
    http.close(cancel);
    http.close(cancel);

    http.setTimeouts(options, 5000, 1000);
    http.StreamResponse timeout = http.open("GET", registry + "/timeout", emptyHeaders, "", options);
    try {
        http.read(timeout, 1);
        return 7;
    } catch (Error error) {
        trace("read failed");
    }
    http.setTimeouts(options, 5000, 5000);
    http.StreamResponse cleanup = http.open("GET", registry + "/cleanup", emptyHeaders, "", options);
    trace(http.status(cleanup));
    return 0;
}`
	in := driver.Memory("http_stream.rsc", []byte(src))
	in.Args = []string{registry.URL, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: registry.Certificate().Raw}))}
	var out strings.Builder
	code, ds, err := driver.RunInput(in, &out)
	if code != 0 || len(ds) != 0 || err != nil {
		t.Fatalf("exit %d, diagnostics %v, error %v", code, ds, err)
	}
	if want := strconv.Itoa(layerSize) + "\nread failed\n200\n"; out.String() != want {
		t.Errorf("output %q, want %q", out.String(), want)
	}
	pending := map[string]bool{"/cancel": true, "/timeout": true, "/cleanup": true}
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for len(pending) != 0 {
		select {
		case path := <-disconnected:
			delete(pending, path)
		case <-timer.C:
			t.Fatalf("requests still active: %v", pending)
		}
	}
}

func newHTTPFixture(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		t.Skipf("cannot bind a loopback socket: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return &httptest.Server{Listener: listener, Config: &http.Server{Handler: handler}}
}

func TestEnvironmentInGoVM(t *testing.T) {
	const key = "RUNESCRIPT_ENV_FIXTURE"
	t.Setenv(key, "initial")
	in := driver.Memory("env.rsc", []byte(`package app;
use "std:env";
use "std:process";

protected int main() {
    string name = process.args()[0];
    if (!env.has(name) || env.get(name) != "initial") {
        return 1;
    }
    env.set(name, "");
    if (!env.has(name) || !process.hasEnv(name) || process.env(name) != "") {
        return 2;
    }
    env.unset(name);
    if (env.has(name) || env.get(name) != "") {
        return 3;
    }
    env.set(name, "a=b");
    for each (string entry in env.entries()) {
        if (entry == name + "=a=b") {
            return 0;
        }
    }
    return 4;
}`))
	in.Args = []string{key}
	code, ds, err := driver.RunInput(in, &strings.Builder{})
	if code != 0 || len(ds) != 0 || err != nil {
		t.Fatalf("exit %d, diagnostics %v, error %v", code, ds, err)
	}
	if got := os.Getenv(key); got != "a=b" {
		t.Errorf("host environment value %q, want a=b", got)
	}
}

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
