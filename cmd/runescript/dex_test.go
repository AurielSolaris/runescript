package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"hash/adler32"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDEXBuild(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	for _, name := range []string{"branch-call.rsc", "core.rsc", "numeric-parity.rsc", "archive.rsc"} {
		t.Run(name, func(t *testing.T) {
			checkDEXBuild(t, filepath.Join("tests", "testdata", "dex", name))
		})
	}
}

func checkDEXBuild(t *testing.T, src string) {
	t.Helper()
	var stderr bytes.Buffer
	if code := cli([]string{"run", src}, io.Discard, &stderr); code != 42 {
		t.Fatalf("reference run returned %d, want 42: %s", code, &stderr)
	}

	build := func(name string) []byte {
		t.Helper()
		out := filepath.Join(t.TempDir(), name)
		if code := cli([]string{"build", "--target", "dex", "-o", out, src}, io.Discard, &stderr); code != 0 {
			t.Fatalf("DEX build returned %d: %s", code, &stderr)
		}
		image, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return image
	}
	image := build("classes.dex")
	if len(image) < 112 || string(image[:8]) != "dex\n035\x00" {
		t.Fatal("missing DEX 035 header")
	}
	if got := binary.LittleEndian.Uint32(image[32:]); int(got) != len(image) {
		t.Fatalf("header reports %d bytes, want %d", got, len(image))
	}
	if got := binary.LittleEndian.Uint32(image[88:]); got < 2 {
		t.Fatalf("header reports %d methods, expected an entry and other method references", got)
	}
	digest := sha1.Sum(image[32:])
	if !bytes.Equal(image[12:32], digest[:]) || binary.LittleEndian.Uint32(image[8:]) != adler32.Checksum(image[12:]) {
		t.Fatal("incorrect DEX digest or checksum")
	}
	if next := build("again.dex"); !bytes.Equal(image, next) {
		t.Fatal("DEX rebuild changed the file")
	}
}

func TestDEXRejectsUnsupportedTargetOperations(t *testing.T) {
	for _, source := range []string{
		"package p; use \"std:process\"; protected int main() { return process.args().length; }",
		"package p; private int many(int a, int b, int c, int d, int e, int f, int g, int h, int i) { return i; } protected int main() { return many(1,2,3,4,5,6,7,8,9); }",
	} {
		src := write(t, source)
		out := filepath.Join(t.TempDir(), "classes.dex")
		var stderr bytes.Buffer
		code := cli([]string{"build", "--target", "dex", "-o", out, src}, io.Discard, &stderr)
		if code != exitCompileError || !strings.Contains(stderr.String(), "ASX-TARGET-013") {
			t.Fatalf("build returned %d: %s", code, &stderr)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatalf("failed build left an artifact or stat failed: %v", err)
		}
	}
}

func TestDEXFarBranch(t *testing.T) {
	var source strings.Builder
	source.WriteString("package main;\nprivate int select(int n) {\n  if (n != 0) {\n")
	for range 6500 {
		source.WriteString("    n = 7;\n")
	}
	source.WriteString("    return n;\n  }\n  return 42;\n}\nprotected int main() { return select(0); }\n")
	// Parameters are read-only. Use a deliberately sizable block of local
	// assignments so the skipped arm is beyond if-*'s short displacement.
	program := strings.Replace(source.String(), "int n) {\n  if", "int input) {\n  int n = input;\n  if", 1)
	checkDEXBuild(t, write(t, program))
}
