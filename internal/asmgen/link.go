package asmgen

import (
	"bytes"
	"debug/elf"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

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
	return LinkWithCUDA(asm, output, false)
}

// LinkWithCUDA optionally includes the dynamically loaded CUDA matrix backend.
func LinkWithCUDA(asm []byte, output string, cuda bool) error {
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "386") {
		return fmt.Errorf("native linking requires Linux x86 or x86-64; use --target asm to emit NASM source")
	}
	profile, format := X86_64, "elf64"
	asm, simd := bytes.CutPrefix(asm, []byte(simdMarker))
	if bytes.HasPrefix(asm, []byte(profilePrefix)) {
		name, body, ok := bytes.Cut(asm[len(profilePrefix):], []byte("\n"))
		if !ok {
			return fmt.Errorf("missing CPU profile")
		}
		profile, asm = string(name), body
	}
	body := bytes.TrimPrefix(asm, []byte(abi.HostMarker))
	body, graphics := bytes.CutPrefix(body, []byte(abi.GraphicsMarker))
	body, crypto := bytes.CutPrefix(body, []byte(abi.CryptoMarker))
	body, matrix := bytes.CutPrefix(body, []byte(abi.MatrixMarker))
	if bytes.HasPrefix(body, []byte(x86.Header)) {
		profile, format = X86, "elf32"
	}
	if cuda && format != "elf64" {
		return fmt.Errorf("CUDA requires a Linux x86-64 target")
	}
	flags, err := libc.FlagsWithSIMD(profile, simd)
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
	if graphics {
		gfxFlags, err := systemRaylib(dir, flags)
		if err != nil {
			return err
		}
		args = append(args, gfxFlags...)
	}
	if crypto {
		args = append(args, "-DRS_USE_LIBCRYPTO", "-lcrypto")
	}
	if matrix {
		args = append(args, "-DRS_USE_MATRIX", "-lm")
		if cuda {
			args = append(args, "-DRS_USE_MATRIX_CUDA", "-ldl")
		}
	}
	if err := runTool("cc", args...); err != nil {
		if crypto {
			return fmt.Errorf("linking std:crypto requires OpenSSL 3 or later for %s: %w", profile, err)
		}
		return err
	}
	return os.Rename(exe, output)
}

// Resolve the system library's actual ELF name for this target. The runtime
// loads it explicitly so a missing library produces a RuneScript error.
func systemRaylib(dir string, targetFlags []string) ([]string, error) {
	pkgVariable := func(name string) (string, error) {
		out, err := exec.Command("pkg-config", "--variable="+name, "raylib").Output()
		if err != nil || len(bytes.TrimSpace(out)) == 0 {
			return "", fmt.Errorf("raylib not installed")
		}
		return strings.TrimSpace(string(out)), nil
	}
	include, err := pkgVariable("includedir")
	if err != nil {
		return nil, err
	}
	lib, err := pkgVariable("libdir")
	if err != nil {
		return nil, err
	}
	probe := filepath.Join(dir, "raylib-probe")
	args := append([]string{}, targetFlags...)
	args = append(args, "-I", include, "-L", lib, "-x", "c", "-", "-o", probe, "-lraylib")
	cmd := exec.Command("cc", args...)
	cmd.Stdin = strings.NewReader("#include <raylib.h>\nint main(void) { return IsWindowReady(); }\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("raylib not installed: %w\n%s", err, out)
	}
	image, err := elf.Open(probe)
	if err != nil {
		return nil, err
	}
	defer image.Close()
	libraries, err := image.ImportedLibraries()
	if err != nil {
		return nil, err
	}
	for _, name := range libraries {
		if name == "libraylib.so" || strings.HasPrefix(name, "libraylib.so.") {
			return []string{"-I", include, fmt.Sprintf("-DRS_RAYLIB_SONAME=%q", name), "-ldl"}, nil
		}
	}
	return nil, fmt.Errorf("raylib not installed: a system shared library is required")
}

func runTool(name string, args ...string) error {
	output, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w\n%s", name, err, output)
	}
	return nil
}
