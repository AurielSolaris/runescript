package asmgen

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

//go:embed target/native_runtime.c
var nativeRuntime []byte

//go:embed target/native_json.h
var nativeJSON []byte

// Link assembles NASM source and links a Linux x86-64 executable.
func Link(asm []byte, output string) error {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return fmt.Errorf("native linking requires Linux x86-64; use --target asm to emit NASM source")
	}
	output, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(output), ".runescript-native-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	source, object, exe := filepath.Join(dir, "main.asm"), filepath.Join(dir, "main.o"), filepath.Join(dir, "main")
	if err := os.WriteFile(source, asm, 0o644); err != nil {
		return err
	}
	if err := runTool("nasm", "-f", "elf64", "-o", object, source); err != nil {
		return err
	}
	args := []string{"-o", exe, object}
	if bytes.HasPrefix(asm, []byte(hostMarker)) {
		rt := filepath.Join(dir, "native_runtime.c")
		if err := os.WriteFile(rt, nativeRuntime, 0o644); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "native_json.h"), nativeJSON, 0o644); err != nil {
			return err
		}
		args = append(args, "-O2", "-fno-strict-aliasing", rt)
	}
	if err := runTool("cc", args...); err != nil {
		return err
	}
	return os.Rename(exe, output)
}

func runTool(name string, args ...string) error {
	output, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w\n%s", name, err, output)
	}
	return nil
}
