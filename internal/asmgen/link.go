package asmgen

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/AurielSolaris/runescript/internal/asmgen/abi"
	"github.com/AurielSolaris/runescript/internal/asmgen/arch/x86"
	"github.com/AurielSolaris/runescript/libc"
)

//go:embed target/*
var support embed.FS

func extract(dir string, files fs.FS) error {
	return fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, name)
		if d.IsDir() {
			return os.MkdirAll(dst, 0755)
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0644)
	})
}

// Link assembles and links the selected Linux ELF ABI.
func Link(asm []byte, output string) error {
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "386") {
		return fmt.Errorf("native linking requires Linux x86 or x86-64; use --target asm to emit NASM source")
	}
	profile, format := X86_64, "elf64"
	if bytes.HasPrefix(asm, []byte(profilePrefix)) {
		name, body, ok := bytes.Cut(asm[len(profilePrefix):], []byte("\n"))
		if !ok {
			return fmt.Errorf("missing CPU profile")
		}
		profile, asm = string(name), body
	}
	if bytes.HasPrefix(asm, []byte(x86.Header)) {
		profile, format = X86, "elf32"
	}
	flags, err := libc.Flags(profile)
	if err != nil {
		return err
	}
	output, err = filepath.Abs(output)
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
	if err := runTool("nasm", "-f", format, "-o", object, source); err != nil {
		return err
	}
	args := append(flags, "-o", exe, object)
	if bytes.HasPrefix(asm, []byte(abi.HostMarker)) {
		if err := extract(dir, support); err != nil {
			return err
		}
		if err := extract(filepath.Join(dir, "libc"), libc.Sources); err != nil {
			return err
		}
		args = append(args, "-O2", "-ffp-contract=off", "-fno-strict-aliasing", "-I", dir, filepath.Join(dir, "target", "native_runtime.c"))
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
