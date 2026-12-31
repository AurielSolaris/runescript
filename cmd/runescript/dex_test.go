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
	src := filepath.Join("..", "..", "tests", "testdata", "dex", "branch-call.rsc")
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
	if got := binary.LittleEndian.Uint32(image[88:]); got != 2 {
		t.Fatalf("header reports %d methods, want 2", got)
	}
	digest := sha1.Sum(image[32:])
	if !bytes.Equal(image[12:32], digest[:]) || binary.LittleEndian.Uint32(image[8:]) != adler32.Checksum(image[12:]) {
		t.Fatal("incorrect DEX digest or checksum")
	}
	if next := build("again.dex"); !bytes.Equal(image, next) {
		t.Fatal("DEX rebuild changed the file")
	}
}

func TestDEXRejectsNullableValuesAndUncheckedArithmetic(t *testing.T) {
	for _, source := range []string{
		"package p; protected int main() { return int.null; }",
		"package p; private int inc(int n) { return n + 1; } protected int main() { return inc(2147483647); }",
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
