package libc

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMatrix(t *testing.T) {
	for _, platform := range []string{"linux", "windows", "netbsd"} {
		t.Run(platform, func(t *testing.T) {
			for _, profile := range []string{"x86", "x86-64", "x86-64-v2", "x86-64-v3", "x86-64-v4", "native"} {
				t.Run(profile, func(t *testing.T) {
					flags, err := Flags(profile)
					if err != nil {
						t.Fatal(err)
					}
					cpu, arch := "x86_64", "amd64"
					if profile == "x86" {
						cpu, arch = "i686", "i386"
					}
					cc := "cc"
					cross := platform != runtime.GOOS
					if cross {
						cc = "clang"
						var root, target string
						switch platform {
						case "windows":
							root = os.Getenv("RUNE_MINGW_ROOT")
							target = cpu + "-w64-windows-gnu"
							arch = cpu + "-w64-mingw32"
						case "netbsd":
							root = os.Getenv("RUNE_NETBSD_ROOT")
							target = cpu + "-unknown-netbsd"
						}
						if root == "" {
							t.Skip("cross sysroot not configured")
						}
						flags = append(flags, "--target="+target, "--sysroot="+filepath.Join(root, arch))
					} else if runtime.GOARCH != "amd64" && runtime.GOARCH != "386" {
						t.Skip("requires x86 compiler")
					}
					if _, err := exec.LookPath(cc); err != nil {
						t.Skip(err)
					}
					dir := t.TempDir()
					if !cross && profile == "x86" && runtime.GOARCH == "amd64" {
						probe := exec.Command(cc, "-m32", "-x", "c", "-include", "stdlib.h", "-c", "-", "-o", filepath.Join(dir, "probe.o"))
						if err := probe.Run(); err != nil {
							t.Skip("no 32-bit headers")
						}
					}
					out := filepath.Join(dir, "check")
					run := !cross && (profile == "native" || (profile == "x86-64" && runtime.GOARCH == "amd64"))
					if !run {
						flags = append(flags, "-c")
					}
					if runtime.GOOS == "windows" {
						out += ".exe"
					}
					flags = append(flags, "-O2", "-Wall", "-Werror", "-I.", "testdata/check.c", "-o", out)
					if msg, err := exec.Command(cc, flags...).CombinedOutput(); err != nil {
						t.Fatalf("%v: %s", err, msg)
					}
					if run {
						input := filepath.Join(dir, "input")
						if err := os.WriteFile(input, []byte("abc"), 0600); err != nil {
							t.Fatal(err)
						}
						if msg, err := exec.Command(out, input).CombinedOutput(); err != nil || string(msg) != "abc" {
							t.Fatalf("%v: %q", err, msg)
						}
					}
				})
			}
		})
	}
}
