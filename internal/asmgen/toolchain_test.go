package asmgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExternalLibcInputs(t *testing.T) {
	root, host := t.TempDir(), t.TempDir()
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	fixture := func(dir, name string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	header := fixture(root, "usr/include/stdio.h")
	startup := fixture(root, "usr/lib32/Scrt1.o")
	library := fixture(root, "usr/lib32/libc.so")
	compilerHeader := fixture(host, "gcc/include/stddef.h")
	hostStartup := fixture(host, "usr/lib32/Scrt1.o")
	hostHeader := fixture(host, "usr/include/stdio.h")
	escapedHeader := filepath.Join(root, "usr/include/escaped.h")
	if err := os.Symlink(hostHeader, escapedHeader); err != nil {
		t.Fatal(err)
	}
	tc := cToolchain{sysroot: root, work: t.TempDir(), compilerIncludes: []string{filepath.Dir(compilerHeader)}}
	for _, tt := range []struct {
		name, header, startup, library, want string
	}{
		{"target inputs", header, startup, library, ""},
		{"host startup", header, hostStartup, library, "outside the sysroot"},
		{"host header", hostHeader, startup, library, "outside the sysroot"},
		{"escaping symlink", escapedHeader, startup, library, "outside the sysroot"},
		{"missing libc", header, startup, "", "did not use a shared libc"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			trace := strings.Join([]string{". " + tt.header, ".. " + compilerHeader, tt.startup, tt.library}, "\n")
			err := tc.validateInputs(trace)
			switch {
			case tt.want == "" && err != nil:
				t.Fatal(err)
			case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
				t.Fatalf("wanted %q, got %v", tt.want, err)
			}
		})
	}
}
