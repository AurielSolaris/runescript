package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRUtilsCompareChunks(t *testing.T) {
	requireNativeInlineAsm(t)
	suite, err := filepath.Abs("../../examples/r-utils")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(suite)
	src := filepath.Join(suite, "r-cmp.rsc")
	binary := buildInlineAsmNative(t, src)
	dir := t.TempDir()
	data := bytes.Repeat([]byte{'a', 0, 255, '\n'}, 20000)
	left := filepath.Join(dir, "left")
	right := filepath.Join(dir, "right")
	if err := os.WriteFile(left, data, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		data     []byte
		quiet    bool
		status   int
		expected string
	}{
		{"equal", data, false, 0, ""},
		{"late difference", append(bytes.Clone(data[:len(data)-1]), 'x'), false, 1, "differ: byte 80000, line 20000"},
		{"EOF", data[:len(data)-1], false, 1, "after byte 79999"},
		{"quiet", []byte{'x'}, true, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(right, tc.data, 0o600); err != nil {
				t.Fatal(err)
			}
			args := []string{left, right}
			if tc.quiet {
				args = append([]string{"-s"}, args...)
			}
			wantOut, wantErr := &bytes.Buffer{}, &bytes.Buffer{}
			driverArgs := append([]string{"run", src}, args...)
			if code := cli(driverArgs, wantOut, wantErr); code != tc.status {
				t.Fatalf("VM status %d, want %d: %s %s", code, tc.status, wantOut, wantErr)
			}
			cmd := exec.Command(binary, args...)
			out, stderr := &bytes.Buffer{}, &bytes.Buffer{}
			cmd.Stdout, cmd.Stderr = out, stderr
			status := 0
			if err := cmd.Run(); err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				status = exit.ExitCode()
			}
			if status != tc.status || out.String() != wantOut.String() || stderr.String() != wantErr.String() ||
				!strings.Contains(out.String()+stderr.String(), tc.expected) {
				t.Fatalf("native status %d stdout %q stderr %q, VM stdout %q stderr %q",
					status, out, stderr, wantOut, wantErr)
			}
		})
	}
}

func TestStreamByteRangesJavaScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip(err)
	}
	src := write(t, `package p;
use "std:io";
protected int main() {
    Array<uint8> a = [1, 10, 10, 9, 255];
    Array<uint8> b = [10, 10, 7];
    trace(io.stream.commonPrefix(a, 1, b, 0, 3), io.stream.countByte(a, 2, 3, 10));
    trace(io.stream.countByte(a, 5, 0, 10));
    try { trace(io.stream.commonPrefix(a, 5, b, 0, 1)); }
    catch (RangeError e) { trace("range"); }
    return 0;
}`)
	mod := filepath.Join(filepath.Dir(src), "out.mjs")
	var stderr strings.Builder
	if code := cli([]string{"build", "--target", "js", "-o", mod, src}, io.Discard, &stderr); code != 0 {
		t.Fatalf("JavaScript exit %d: %s", code, &stderr)
	}
	out, err := exec.Command(node, mod).CombinedOutput()
	if err != nil || string(out) != "2 1\n0\nrange\n" {
		t.Fatalf("JavaScript output %q: %v", out, err)
	}
}
