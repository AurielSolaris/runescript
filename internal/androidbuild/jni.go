package androidbuild

import (
	"bytes"
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type nativeLibrary struct {
	archivePath string
	data        []byte
}

const jniLibrary = "librunescript_jni.so"

func compileJNI(work string, opts Options) ([]nativeLibrary, error) {
	if len(opts.JNISources) == 0 {
		if len(opts.JNISymbols) != 0 || opts.NDK != "" || opts.JNIABIs != "" {
			return nil, fmt.Errorf("JNI requires at least one --android-jni-source")
		}
		return nil, nil
	}
	if len(opts.JNISymbols) == 0 {
		return nil, fmt.Errorf("--android-jni-source requires a rune:jni call")
	}
	ndk := opts.NDK
	if ndk == "" {
		ndk = os.Getenv("ANDROID_NDK_HOME")
	}
	if ndk == "" {
		ndk = filepath.Join(opts.SDK, "ndk", "28.2.13676358")
	}
	host := runtime.GOOS + "-x86_64"
	bin := filepath.Join(ndk, "toolchains", "llvm", "prebuilt", host, "bin")
	if _, err := os.Stat(filepath.Join(bin, "clang")); err != nil {
		return nil, fmt.Errorf("Android NDK clang: %w (use --android-ndk)", err)
	}
	abis := opts.JNIABIs
	if abis == "" {
		abis = "arm64-v8a,x86_64"
	}
	run := func(program string, args ...string) error {
		output, err := exec.Command(filepath.Join(bin, program), args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("NDK %s: %w\n%s", program, err, strings.TrimSpace(string(output)))
		}
		return nil
	}

	seen := map[string]bool{}
	var libraries []nativeLibrary
	for _, abi := range strings.Split(abis, ",") {
		var triple string
		var machine elf.Machine
		switch abi {
		case "arm64-v8a":
			triple, machine = "aarch64-linux-android23", elf.EM_AARCH64
		case "x86_64":
			triple, machine = "x86_64-linux-android23", elf.EM_X86_64
		default:
			return nil, fmt.Errorf("unsupported JNI ABI %q (use arm64-v8a or x86_64)", abi)
		}
		if seen[abi] {
			return nil, fmt.Errorf("duplicate JNI ABI %q", abi)
		}
		seen[abi] = true
		var objects []string
		linker := "clang"
		for i, source := range opts.JNISources {
			lang, err := nativeLanguage(source)
			if err != nil {
				return nil, err
			}
			if lang == "clang++" {
				linker = lang
			}
			source, err = filepath.Abs(source)
			if err != nil {
				return nil, err
			}
			object := filepath.Join(work, fmt.Sprintf("%s-%d.o", abi, i))
			if err := run(lang, "--target="+triple, "-O2", "-fPIC", "-fvisibility=hidden", "-c", source, "-o", object); err != nil {
				return nil, err
			}
			objects = append(objects, object)
		}
		lib := filepath.Join(work, abi+"-"+jniLibrary)
		args := []string{"--target=" + triple, "-shared", "-Wl,--no-undefined", "-Wl,-z,max-page-size=16384",
			"-Wl,-soname," + jniLibrary, "-Wl,--strip-all", "-o", lib}
		if linker == "clang++" {
			args = append(args, "-static-libstdc++")
		}
		if err := run(linker, append(args, objects...)...); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(lib)
		if err != nil {
			return nil, err
		}
		if err := verifyJNI(data, machine, opts.JNISymbols); err != nil {
			return nil, fmt.Errorf("JNI %s: %w", abi, err)
		}
		libraries = append(libraries, nativeLibrary{"lib/" + abi + "/" + jniLibrary, data})
	}
	return libraries, nil
}

func nativeLanguage(path string) (string, error) {
	switch filepath.Ext(path) {
	case ".c":
		return "clang", nil
	case ".cc", ".cpp", ".cxx", ".C":
		return "clang++", nil
	default:
		return "", fmt.Errorf("unsupported JNI source extension in %q", path)
	}
}

func verifyJNI(data []byte, machine elf.Machine, required []string) error {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer f.Close()
	if f.Machine != machine || f.Class != elf.ELFCLASS64 || f.Type != elf.ET_DYN {
		return fmt.Errorf("expected a shared library for %s", machine)
	}
	for _, segment := range f.Progs {
		if segment.Type == elf.PT_LOAD && (segment.Align < 16384 || segment.Off%16384 != segment.Vaddr%16384) {
			return fmt.Errorf("ELF load segment is incompatible with 16 KiB pages")
		}
	}
	symbols, err := f.DynamicSymbols()
	if err != nil {
		return err
	}
	exported := map[string]bool{}
	for _, symbol := range symbols {
		if symbol.Section != elf.SHN_UNDEF && elf.ST_TYPE(symbol.Info) == elf.STT_FUNC &&
			elf.ST_BIND(symbol.Info) != elf.STB_LOCAL && elf.ST_VISIBILITY(symbol.Other) == elf.STV_DEFAULT {
			exported[symbol.Name] = true
		}
	}
	for _, name := range required {
		if !exported[name] {
			return fmt.Errorf("missing JNI export %s (use JNIEXPORT and extern \"C\" in C++)", name)
		}
	}
	return nil
}
