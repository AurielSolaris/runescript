package asmgen

import (
	"debug/elf"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type cToolchain struct {
	compiler, selection, sysroot, work string
	flags, compilerIncludes            []string
	libraryDirs                        []string
	class                              elf.Class
	machine                            elf.Machine
}

func selectToolchain(opts LinkOptions, flags []string, format, work string) (cToolchain, error) {
	tc := cToolchain{compiler: opts.Compiler, selection: opts.ExternLibc, flags: flags, work: work}
	arch := "x86_64"
	tc.class, tc.machine = elf.ELFCLASS64, elf.EM_X86_64
	if format == "elf32" {
		arch = "i686"
		tc.class, tc.machine = elf.ELFCLASS32, elf.EM_386
	}
	if tc.selection == "" {
		tc.selection = "native"
	}
	if tc.compiler == "" {
		candidates := []string{"cc"}
		switch tc.selection {
		case "gnu":
			candidates = []string{arch + "-linux-gnu-gcc", "cc"}
		case "musl":
			candidates = []string{arch + "-linux-musl-gcc", "musl-gcc"}
			if format == "elf32" {
				candidates = []string{"i686-linux-musl-gcc", "i386-linux-musl-gcc", "musl-gcc"}
			}
		}
		for _, candidate := range candidates {
			if path, err := exec.LookPath(candidate); err == nil {
				tc.compiler = path
				break
			}
		}
		if tc.compiler == "" {
			return tc, fmt.Errorf("--externlibc=%s: no C compiler for %s (tried %s); use --cc", tc.selection, arch, strings.Join(candidates, ", "))
		}
	} else if _, err := exec.LookPath(tc.compiler); err != nil {
		return tc, fmt.Errorf("--cc=%s: %w", tc.compiler, err)
	}

	switch tc.selection {
	case "native":
	case "gnu":
		tc.flags = append(tc.flags, "-DRS_REQUIRE_GLIBC")
	case "musl":
		tc.flags = append(tc.flags, "-DRS_REQUIRE_MUSL")
	default:
		root, err := filepath.Abs(tc.selection)
		if err != nil {
			return tc, err
		}
		tc.sysroot, err = filepath.EvalSymlinks(root)
		if err != nil {
			return tc, fmt.Errorf("external libc %q: %w", tc.selection, err)
		}
		if info, err := os.Stat(tc.sysroot); err != nil || !info.IsDir() {
			return tc, fmt.Errorf("external libc %q: expected a sysroot directory", tc.selection)
		}
		tc.work, err = filepath.EvalSymlinks(work)
		if err != nil {
			return tc, err
		}
		tc.flags = append(tc.flags, "--sysroot="+tc.sysroot)
		if err := tc.selectSysrootLibraries(); err != nil {
			return tc, fmt.Errorf("external libc %q: %w", tc.sysroot, err)
		}
		for _, name := range []string{"include", "include-fixed"} {
			include := tc.query("-print-file-name=" + name)
			if path, err := filepath.EvalSymlinks(include); filepath.IsAbs(include) && err == nil {
				tc.compilerIncludes = append(tc.compilerIncludes, path)
			}
		}
	}
	return tc, nil
}

func (tc *cToolchain) selectSysrootLibraries() error {
	// Some native GCC builds still prefer their configured host startup
	// objects with --sysroot. Give the driver only the selected CRT files
	// via -B so it cannot search the sysroot for compiler executables.
	var dirs []string
	if multiarch := tc.query("-print-multiarch"); multiarch != "" {
		dirs = append(dirs, "usr/lib/"+multiarch, "lib/"+multiarch)
	}
	if tc.class == elf.ELFCLASS32 {
		dirs = append(dirs, "usr/lib32", "lib32")
	} else {
		dirs = append(dirs, "usr/lib64", "lib64")
	}
	dirs = append(dirs, "usr/lib", "lib")
	for _, dir := range dirs {
		path, err := filepath.EvalSymlinks(filepath.Join(tc.sysroot, dir))
		if err == nil && isWithin(tc.sysroot, path) && !slices.Contains(tc.libraryDirs, path) {
			tc.libraryDirs = append(tc.libraryDirs, path)
			tc.flags = append(tc.flags, "-L"+path)
		}
	}

	crt := filepath.Join(tc.work, "startup")
	if err := os.Mkdir(crt, 0o755); err != nil {
		return err
	}
	crtDirs := []string{crt}
	if multi := filepath.Clean(tc.query("-print-multi-directory")); multi != "." && filepath.IsLocal(multi) {
		dir := filepath.Join(crt, multi)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		crtDirs = append(crtDirs, dir)
	}
	for _, name := range []string{"crt1.o", "Scrt1.o", "crti.o", "crtn.o"} {
		for _, dir := range tc.libraryDirs {
			path, err := filepath.EvalSymlinks(filepath.Join(dir, name))
			if err != nil || !isWithin(tc.sysroot, path) {
				continue
			}
			object, err := elf.Open(path)
			if err != nil {
				continue
			}
			match := object.Type == elf.ET_REL && object.Class == tc.class && object.Machine == tc.machine
			object.Close()
			if match {
				for _, dir := range crtDirs {
					if err := os.Symlink(path, filepath.Join(dir, name)); err != nil {
						return err
					}
				}
				break
			}
		}
	}
	tc.flags = append(tc.flags, "-B"+crt+string(filepath.Separator))
	return nil
}

func (tc cToolchain) command(args ...string) *exec.Cmd {
	cmd := exec.Command(tc.compiler, append(append([]string(nil), tc.flags...), args...)...)
	if tc.sysroot != "" {
		env := slices.DeleteFunc(cmd.Environ(), func(entry string) bool {
			name, _, _ := strings.Cut(entry, "=")
			switch name {
			case "CPATH", "C_INCLUDE_PATH", "LIBRARY_PATH", "COMPILER_PATH", "GCC_EXEC_PREFIX":
				return true
			default:
				return false
			}
		})
		cmd.Env = append(env, "TMPDIR="+tc.work, "LC_ALL=C")
	}
	return cmd
}

func (tc cToolchain) query(arg string) string {
	out, err := tc.command(arg).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (tc cToolchain) pkgConfigDirs() string {
	var dirs []string
	for _, dir := range tc.libraryDirs {
		dirs = append(dirs, filepath.Join(dir, "pkgconfig"))
	}
	dirs = append(dirs, filepath.Join(tc.sysroot, "usr/share/pkgconfig"))
	return strings.Join(dirs, string(os.PathListSeparator))
}

func (tc cToolchain) link(exe string, input io.Reader, args []string) error {
	if tc.sysroot != "" {
		args = append([]string{"-H", "-Wl,-t"}, args...)
	}
	cmd := tc.command(args...)
	cmd.Stdin = input
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("--externlibc=%s: %s: %w\n%s", tc.selection, tc.compiler, err, out)
	}
	if tc.sysroot != "" {
		if err := tc.validateInputs(string(out)); err != nil {
			return fmt.Errorf("external libc %q: %w", tc.sysroot, err)
		}
	}
	if tc.selection != "native" {
		if err := tc.validateImage(exe); err != nil {
			return fmt.Errorf("--externlibc=%s: %w", tc.selection, err)
		}
	}
	return nil
}

func isWithin(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (tc cToolchain) validateInputs(trace string) error {
	var headers, libc, startup bool
	for line := range strings.SplitSeq(trace, "\n") {
		line = strings.TrimSpace(line)
		header := strings.HasPrefix(line, ".")
		if header {
			line = strings.TrimSpace(strings.TrimLeft(line, "."))
		}
		if !filepath.IsAbs(line) {
			continue
		}
		path, err := filepath.EvalSymlinks(line)
		if err != nil && !header {
			// The driver removes its generated object when it exits.
			if isWithin(tc.work, line) {
				continue
			}
			// Some linkers append the archive member to the archive path.
			if archive, _, ok := strings.Cut(line, ".a("); ok && strings.HasSuffix(line, ")") {
				path, err = filepath.EvalSymlinks(archive + ".a")
			}
		}
		if err != nil {
			return fmt.Errorf("cannot resolve compiler input %q: %w", line, err)
		}
		name := filepath.Base(line)
		if isWithin(tc.sysroot, path) {
			headers = headers || header && name == "stdio.h"
			libc = libc || !header && (name == "libc.so" || strings.HasPrefix(name, "libc.so."))
			startup = startup || !header && (name == "crt1.o" || name == "Scrt1.o")
			continue
		}
		if isWithin(tc.work, path) {
			continue
		}
		if header {
			for _, include := range tc.compilerIncludes {
				if isWithin(include, path) {
					path = ""
					break
				}
			}
			if path == "" {
				continue
			}
		} else if strings.HasPrefix(name, "libgcc") || strings.HasPrefix(name, "libatomic") ||
			strings.HasPrefix(name, "clang_rt.") || strings.HasPrefix(name, "libclang_rt.") ||
			strings.HasPrefix(name, "crtbegin") || strings.HasPrefix(name, "crtend") {
			continue
		}
		return fmt.Errorf("compiler selected %q outside the sysroot", path)
	}
	switch {
	case !headers:
		return fmt.Errorf("compiler did not use stdio.h from the sysroot")
	case !libc:
		return fmt.Errorf("linker did not use a shared libc from the sysroot")
	case !startup:
		return fmt.Errorf("linker did not use crt1.o or Scrt1.o from the sysroot")
	}
	return nil
}

func (tc cToolchain) validateImage(exe string) error {
	image, err := elf.Open(exe)
	if err != nil {
		return err
	}
	defer image.Close()
	if image.Class != tc.class || image.Machine != tc.machine {
		return fmt.Errorf("expected %s %s, got %s %s", tc.class, tc.machine, image.Class, image.Machine)
	}
	var interpreter string
	for _, p := range image.Progs {
		if p.Type == elf.PT_INTERP {
			data, err := io.ReadAll(p.Open())
			if err != nil {
				return err
			}
			interpreter = strings.TrimRight(string(data), "\x00")
			break
		}
	}
	if !filepath.IsAbs(interpreter) {
		return fmt.Errorf("expected an absolute ELF interpreter for a dynamically linked executable")
	}
	name := filepath.Base(interpreter)
	if tc.selection == "gnu" && !strings.HasPrefix(name, "ld-linux") ||
		tc.selection == "musl" && !strings.HasPrefix(name, "ld-musl-") {
		return fmt.Errorf("ELF interpreter %q does not match the requested libc", interpreter)
	}
	if tc.sysroot != "" {
		path, err := filepath.EvalSymlinks(filepath.Join(tc.sysroot, interpreter))
		if err != nil || !isWithin(tc.sysroot, path) {
			return fmt.Errorf("ELF interpreter %q is missing from the sysroot or resolves outside it", interpreter)
		}
		loader, err := elf.Open(path)
		if err != nil {
			return fmt.Errorf("ELF interpreter %q: %w", interpreter, err)
		}
		defer loader.Close()
		if loader.Class != tc.class || loader.Machine != tc.machine {
			return fmt.Errorf("ELF interpreter %q has the wrong architecture", interpreter)
		}
	}
	return nil
}
