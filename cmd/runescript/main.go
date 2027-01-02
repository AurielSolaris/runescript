// Command runescript checks, runs, and compiles RuneScript programs.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	goruntime "runtime"
	"runtime/debug"
	"strings"

	"github.com/AurielSolaris/runescript/internal/androidbuild"
	"github.com/AurielSolaris/runescript/internal/asmgen"
	"github.com/AurielSolaris/runescript/internal/boardgen"
	"github.com/AurielSolaris/runescript/internal/dexgen"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/jsbuild"
	"github.com/AurielSolaris/runescript/internal/jsgen"
	"github.com/AurielSolaris/runescript/internal/jsopt"
	"github.com/AurielSolaris/runescript/internal/lsp"
	"github.com/AurielSolaris/runescript/internal/runtime"
	"github.com/AurielSolaris/runescript/internal/term"
	"github.com/AurielSolaris/runescript/internal/wasmbuild"
	"github.com/AurielSolaris/runescript/internal/webbuild"
	"github.com/AurielSolaris/runescript/libc"
)

// Version is the language/implementation version.
const Version = "1.0.0-dev"

const usage = `usage:
  runescript run [flags] [--watch] [--register-vm] <file> [args...]
                             check and execute a program on the RuneScript VM
                             read arguments with std:process process.args()
                             use --watch to rerun after source changes
  runescript check [flags] [--board <id>] <file>   check a program without running it
  runescript build [flags] [--target js] [-o <out.js>] [--source-map] [--minify] <file>
                             emit JavaScript (the default target)
  runescript build [flags] --target wasm [-o <directory>] [--asset <file>] <file>
  runescript build [flags] --target web [-o <directory>] [--source-map] [--extract-css] [--minify] [--split-routes] [project]
                             build static and hydrated pages with rune:dom
                             --analyze, --report-size or --explain-deps
  runescript build [flags] --target asm [--arch <cpu>] [--simd] [-o <out.asm>] <file>
                             emit Linux x86 or x86-64 NASM
  runescript build [flags] --target native [--arch <cpu>] [--simd] [--cuda] [-o <executable>] <file>
                             assemble and link a supported program using NASM and cc
                             CPUs: x86, x86-64 (default), x86-64-v2,
                             x86-64-v3, x86-64-v4, native
                             --simd enables packed code and requires SSE2 for x86
                             --cuda enables GPU matrix multiplication on Linux x86-64
                             --externlibc <native|gnu|musl|directory> selects the platform libc
                             --cc <compiler> selects the C compiler driver
  runescript build [flags] --target dex [-o <out.dex>] <file>
                             emit experimental standalone Android DEX
  runescript build [flags] --target apk --app-id <id> [-o <out.apk>] <file>
                             build an Android debug APK with a generated launcher
                             --app-label, --android-sdk, --android-build-tools,
                             --android-keystore, --android-res, --android-assets,
                             --android-dex-limit, --android-release, --android-key-alias,
                             --app-version-code, --app-version-name,
                             --android-jni-source, --android-jni-abis, --android-ndk
  runescript build [flags] --target board [--board <id>] [--emit asm|obj|elf] [-o <out>] <file>
                             cross-compile a board program (default artifact: ELF)
  runescript boards          list supported board targets
  runescript init web [--template minimal|dashboard|docs|desktop] [directory]
  runescript preview [--port <n>] [--open] [dist]
  runescript test --browser [--chrome <path>] [project]
  runescript dev [flags] [--port <n>] [--open] [--devtools] [--hmr=false] [file]
                             serve main.rsc or a file with hot updates
                             (default port 5173)
  runescript lsp             run the language server on standard input
                             and output, for editors (see editors/)
  runescript version         print the version and build revision
  runescript --version       same as version
  runescript --help          show this help

flags:
  --color=auto|always|never  color errors red and warnings yellow; auto
                             (the default) colors a terminal unless
                             NO_COLOR is set
  -Werror                    treat warnings as errors
  --module-dir <directory>   resolve imports here for run or check
  --allow <code>[,<code>]    do not report these warnings, e.g.
                             --allow ASX-WARN-002 (may be repeated)
`

// Exit codes used by the CLI itself. A successful `run` exits with the
// value returned by main.
const (
	exitCompileError = 1
	exitRuntimeError = 1
	exitUsage        = 2
)

func main() {
	os.Exit(cli(os.Args[1:], os.Stdout, os.Stderr))
}

func cli(args []string, stdout, stderr io.Writer) int {
	colorMode = term.Auto
	if len(args) == 1 {
		switch args[0] {
		case "version", "--version":
			fmt.Fprintf(stdout, "runescript %s%s\n", Version, buildDetails())
			return 0
		case "help", "-h", "--help":
			fmt.Fprint(stdout, usage)
			return 0
		}
	}
	if len(args) > 0 && (args[0] == "init" || args[0] == "preview" || args[0] == "test") {
		return webCommand(args, stdout, stderr)
	}
	if len(args) >= 1 && args[0] == "build" {
		return build(args[1:], stdout, stderr)
	}
	if len(args) == 1 && args[0] == "boards" {
		listBoards(stdout)
		return 0
	}
	if len(args) >= 1 && args[0] == "dev" {
		return dev(args[1:], stdout, stderr)
	}
	if len(args) >= 1 && args[0] == "lsp" {
		if len(args) == 2 && (args[1] == "-h" || args[1] == "--help") {
			fmt.Fprint(stdout, usage)
			return 0
		}
		return languageServer(args[1:], stdin, stdout, stderr)
	}
	if len(args) < 2 || (args[0] != "run" && args[0] != "check") {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	fs, policy := flags(args[0], stderr)
	moduleDir := fs.String("module-dir", "", "resolve imports from this directory")
	var watching, registerVM bool
	var board string
	if args[0] == "run" {
		fs.BoolVar(&watching, "watch", false, "")
		fs.BoolVar(&registerVM, "register-vm", false, "use the experimental register VM")
	} else {
		fs.StringVar(&board, "board", "", "check for a board target")
	}
	// Everything after the file is the program's own arguments, for run.
	if help, err := parseFlags(fs, args[1:], stdout); help {
		return 0
	} else if err != nil || fs.NArg() < 1 || (args[0] == "check" && fs.NArg() != 1) || policy.err != nil {
		usageError(stderr, policy.err)
		return exitUsage
	}
	in, err := input(fs.Arg(0), stderr)
	if *moduleDir != "" {
		in.Dir = *moduleDir
	}
	in.Warnings = policy.WarningPolicy
	in.RegisterVM = registerVM
	in.Args = fs.Args()[1:]
	in.Stdin, in.Stderr, in.Color = stdin, stderr, colored(stderr)
	if err != nil {
		fmt.Fprintf(stderr, "runescript: %v\n", err)
		return exitUsage
	}
	if watching {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		return watchRun(ctx, in, stdout, stderr)
	}
	if args[0] == "check" {
		info, diags, err := driver.CheckInput(in)
		if err != nil {
			fmt.Fprintf(stderr, "runescript: %v\n", err)
			return exitUsage
		}
		if diags != nil {
			report(stderr, diags)
			return exitCompileError
		}
		if board != "" || info.Board != nil {
			if _, err := boardgen.Prepare(info, board); err != nil {
				return reportCompileError(stderr, err)
			}
		} else if ds := info.NonBoardDiagnostics(); len(ds) != 0 {
			report(stderr, ds)
			return exitCompileError
		}
		return 0
	}
	return runOnce(in, stdout, stderr)
}

// languageServer runs `runescript lsp`. Editors' clients may pass
// --stdio, the only transport, which is accepted and ignored.
func languageServer(args []string, in io.Reader, out, stderr io.Writer) int {
	for _, a := range args {
		if a != "--stdio" {
			fmt.Fprintf(stderr, "runescript lsp: unknown argument %q\n", a)
			return exitUsage
		}
	}
	s := lsp.NewServer(in, out)
	s.Log = stderr
	if err := s.Run(); err != nil {
		fmt.Fprintf(stderr, "runescript lsp: %v\n", err)
		return 1
	}
	return 0
}

// runOnce checks and runs a program and returns the exit status.
func runOnce(in driver.Input, stdout, stderr io.Writer) int {
	code, diags, err := driver.RunInput(in, stdout)
	if diags != nil {
		report(stderr, diags)
		return exitCompileError
	}
	if err != nil {
		var re *runtime.Error
		if errors.As(err, &re) {
			fmt.Fprint(stderr, diagnostics.RenderColor(re.Diag, colored(stderr)))
			return exitRuntimeError
		}
		fmt.Fprintf(stderr, "runescript: %v\n", err)
		return exitUsage
	}
	return code
}

// warningFlags holds the warning flags of a command.
type warningFlags struct {
	driver.WarningPolicy
	err error // a bad code given to --allow
}

// flags returns the flag set of command name, with the warning flags
// defined. Warnings are reported to stderr.
func flags(name string, stderr io.Writer) (*flag.FlagSet, *warningFlags) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	w := &warningFlags{WarningPolicy: driver.WarningPolicy{
		Allow:  map[diagnostics.Code]bool{},
		Report: func(ws []*diagnostics.Diagnostic) { report(stderr, ws) },
	}}
	fs.BoolVar(&w.AsErrors, "Werror", false, "")
	fs.Func("color", "", func(s string) error {
		m, err := term.ParseMode(s)
		if err != nil {
			w.err = err
		}
		colorMode = m
		return nil
	})
	fs.Func("allow", "", func(list string) error {
		for _, s := range strings.Split(list, ",") {
			code, ok := diagnostics.ParseCode(s)
			if !ok || !strings.HasPrefix(string(code), "WARN-") {
				w.err = fmt.Errorf("--allow takes warning codes such as %s, not %q", diagnostics.WarnUnusedVar, strings.TrimSpace(s))
				return nil
			}
			w.Allow[code] = true
		}
		return nil
	})
	return fs, w
}

func parseFlags(fs *flag.FlagSet, args []string, stdout io.Writer) (help bool, err error) {
	err = fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, usage)
		return true, nil
	}
	return false, err
}

// usageError reports err, or prints the usage if err is nil.
func usageError(stderr io.Writer, err error) {
	if err != nil {
		fmt.Fprintf(stderr, "runescript: %v\n", err)
		return
	}
	fmt.Fprint(stderr, usage)
}

// input is the program whose entry file is path. Uses are resolved
// against the working directory. Any file extension is accepted.
func input(path string, notes io.Writer) (driver.Input, error) {
	dir, err := os.Getwd()
	return driver.Input{Path: path, Dir: dir, Notes: notes}, err
}

// buildDetails describes the build from what the Go toolchain recorded:
// the full commit for a build from a checkout, or the module version
// for `go install ...@version`.
func buildDetails() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return formatBuildDetails(info)
}

func formatBuildDetails(info *debug.BuildInfo) string {
	settings := map[string]string{}
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	var parts []string
	switch rev := settings["vcs.revision"]; {
	case rev != "":
		if settings["vcs.modified"] == "true" {
			rev += ", modified"
		}
		parts = append(parts, "commit "+rev)
	case info.Main.Version != "" && info.Main.Version != "(devel)":
		parts = append(parts, info.Main.Version)
	}
	parts = append(parts, goruntime.Version()+" "+goruntime.GOOS+"/"+goruntime.GOARCH)
	return " (" + strings.Join(parts, ", ") + ")"
}

// build implements `runescript build`.
func build(args []string, stdout, stderr io.Writer) int {
	fs, policy := flags("build", stderr)
	target := fs.String("target", "js", "")
	arch := fs.String("arch", "", "")
	board := fs.String("board", "", "")
	emit := fs.String("emit", "elf", "")
	simd := fs.Bool("simd", false, "")
	cuda := fs.Bool("cuda", false, "")
	externLibc := fs.String("externlibc", "native", "")
	cc := fs.String("cc", "", "")
	out := fs.String("o", "", "")
	sourceMap := fs.Bool("source-map", false, "")
	analyze := fs.Bool("analyze", false, "")
	sizes := fs.Bool("report-size", false, "")
	explain := fs.Bool("explain-deps", false, "")
	minify := fs.Bool("minify", false, "")
	splitRoutes := fs.Bool("split-routes", false, "")
	extractCSS := fs.Bool("extract-css", false, "")
	var android androidbuild.Options
	androidDEXLimit := fs.Int("android-dex-limit", 0, "testing cap for indexed references per APK DEX (0 = format limits)")
	fs.StringVar(&android.AppID, "app-id", "", "Android application ID")
	fs.StringVar(&android.Label, "app-label", "", "Android launcher label")
	fs.StringVar(&android.SDK, "android-sdk", "", "Android SDK root")
	fs.StringVar(&android.BuildTools, "android-build-tools", "36.0.0", "Android SDK Build Tools version")
	fs.StringVar(&android.KeyStore, "android-keystore", "", "Android signing keystore")
	fs.BoolVar(&android.Release, "android-release", false, "sign a non-debuggable APK with an explicit keystore")
	fs.StringVar(&android.KeyAlias, "android-key-alias", "", "release keystore alias")
	fs.UintVar(&android.VersionCode, "app-version-code", 1, "Android app version code")
	fs.StringVar(&android.VersionName, "app-version-name", "1", "Android app version name")
	fs.StringVar(&android.Resources, "android-res", "", "Android resource directory")
	fs.StringVar(&android.Assets, "android-assets", "", "Android raw assets directory")
	fs.StringVar(&android.NDK, "android-ndk", "", "Android NDK root")
	fs.StringVar(&android.JNIABIs, "android-jni-abis", "", "comma-separated JNI ABIs (default arm64-v8a,x86_64)")
	fs.Func("android-jni-source", "C or C++ source for the APK JNI library; repeat for multiple files", func(path string) error {
		android.JNISources = append(android.JNISources, path)
		return nil
	})
	var assets []string
	fs.Func("asset", "", func(path string) error {
		assets = append(assets, path)
		return nil
	})
	if help, err := parseFlags(fs, args, stdout); help {
		return 0
	} else if err != nil || (fs.NArg() != 1 && !(*target == "web" && fs.NArg() == 0)) || policy.err != nil {
		usageError(stderr, policy.err)
		return exitUsage
	}
	if (*analyze || *sizes || *explain) && *target != "web" {
		fmt.Fprintln(stderr, "runescript: bundle reports require --target web")
		return exitUsage
	}
	nativeTarget := *target == "asm" || *target == "native"
	boardTarget := *target == "board"
	var linkerFlag string
	var boardFlag string
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "externlibc" || f.Name == "cc" {
			linkerFlag = f.Name
		}
		if f.Name == "board" || f.Name == "emit" {
			boardFlag = f.Name
		}
	})
	if boardFlag != "" && !boardTarget {
		fmt.Fprintf(stderr, "runescript: --%s requires --target board\n", boardFlag)
		return exitUsage
	}
	format := boardgen.Format(*emit)
	if boardTarget && format.Extension() == "" {
		fmt.Fprintf(stderr, "runescript: unknown board artifact %q (expected asm, obj or elf)\n", *emit)
		return exitUsage
	}
	if *target != "apk" {
		var flagName string
		fs.Visit(func(f *flag.Flag) {
			if strings.HasPrefix(f.Name, "android-") || strings.HasPrefix(f.Name, "app-") {
				flagName = f.Name
			}
		})
		if flagName != "" {
			fmt.Fprintf(stderr, "runescript: --%s requires --target apk\n", flagName)
			return exitUsage
		}
	} else if *androidDEXLimit < 0 || *androidDEXLimit > 65536 {
		fmt.Fprintln(stderr, "runescript: --android-dex-limit must be in 0..65536")
		return exitUsage
	} else if android.AppID == "" {
		fmt.Fprintln(stderr, "runescript: --target apk requires --app-id")
		return exitUsage
	}
	if linkerFlag != "" && *target != "native" {
		fmt.Fprintf(stderr, "runescript: --%s requires --target native\n", linkerFlag)
		return exitUsage
	}
	if *externLibc == "" {
		fmt.Fprintln(stderr, "runescript: --externlibc requires native, gnu, musl, or a sysroot directory")
		return exitUsage
	}
	if *cuda && (*target != "native" || *arch == asmgen.X86) {
		fmt.Fprintln(stderr, "runescript: --cuda requires --target native on Linux x86-64")
		return exitUsage
	}
	if *simd && !nativeTarget {
		fmt.Fprintln(stderr, "runescript: --simd requires --target asm or native")
		return exitUsage
	}
	if *arch != "" && !nativeTarget {
		fmt.Fprintln(stderr, "runescript: --arch requires --target asm or native")
		return exitUsage
	}
	if *arch == "" {
		*arch = asmgen.X86_64
	}
	if _, err := libc.Flags(*arch); err != nil {
		fmt.Fprintf(stderr, "runescript: %v\n", err)
		return exitUsage
	}
	if *target != "js" && *target != "wasm" && *target != "web" && *target != "dex" && *target != "apk" && !nativeTarget && !boardTarget {
		fmt.Fprintf(stderr, "runescript: unknown target %q (supported: js, wasm, web, asm, native, dex, apk, board)\n", *target)
		return exitUsage
	}
	if *sourceMap && *target != "js" && *target != "web" {
		fmt.Fprintln(stderr, "runescript: --source-map requires --target js or web")
		return exitUsage
	}
	if *target != "wasm" && len(assets) > 0 {
		fmt.Fprintln(stderr, "runescript: --asset requires --target wasm")
		return exitUsage
	}
	if *minify && *target != "js" && *target != "web" {
		fmt.Fprintln(stderr, "runescript: --minify requires --target js or web")
		return exitUsage
	}
	if *splitRoutes && *target != "web" {
		fmt.Fprintln(stderr, "runescript: --split-routes requires --target web")
		return exitUsage
	}
	if *extractCSS && *target != "web" {
		fmt.Fprintln(stderr, "runescript: --extract-css requires --target web")
		return exitUsage
	}
	path := fs.Arg(0)
	if *target == "web" {
		if path == "" {
			path = "."
		}
		var pages []webbuild.PageReport
		if *out == "" {
			*out = filepath.Join(path, "dist")
		}
		ds, err := webbuild.Build(path, *out, webbuild.Options{
			PageReport: func(page webbuild.PageReport) { pages = append(pages, page) },
			Version:    Version, Warnings: policy.WarningPolicy, Notes: stderr,
			SourceMap: *sourceMap, ExtractCSS: *extractCSS, Minify: *minify, SplitRoutes: *splitRoutes,
		})
		if len(ds) > 0 {
			report(stderr, ds)
			return exitCompileError
		}
		if err != nil {
			fmt.Fprintf(stderr, "runescript: %v\n", err)
			return exitUsage
		}
		if *analyze || *explain {
			for _, page := range pages {
				if page.Module == "" {
					fmt.Fprintf(stdout, "%s (%s) -> static HTML", page.Page, page.Entry)
				} else {
					fmt.Fprintf(stdout, "%s (%s) -> %s -> %s", page.Page, page.Entry, page.Module, page.Runtime)
				}
				if page.Common != "" {
					fmt.Fprintf(stdout, " -> %s", page.Common)
				}
				fmt.Fprintf(stdout, "\n  %s\n", strings.Join(page.Helpers, ", "))
				if len(page.Routes) > 0 {
					fmt.Fprintf(stdout, "  Lazy routes: %s\n", strings.Join(page.Routes, ", "))
				}
				if len(page.Styles) > 0 {
					fmt.Fprintf(stdout, "  CSS: %s\n", strings.Join(page.Styles, ", "))
				}
			}
		}
		if *analyze || *sizes {
			if err := reportWebSize(*out, stdout); err != nil {
				fmt.Fprintln(stderr, err)
				return exitUsage
			}
		}
		return 0
	}
	if *out == "" {
		*out = strings.TrimSuffix(path, filepath.Ext(path))
		switch *target {
		case "wasm":
			*out += "-web"
		case "asm":
			*out += ".asm"
		case "native":
			*out += "-native"
		case "dex":
			*out += ".dex"
		case "apk":
			*out += ".apk"
		case "board":
			*out += format.Extension()
		default:
			*out += ".js"
		}
	}
	if same(path, *out) {
		fmt.Fprintf(stderr, "runescript: the output file %s would overwrite the source; choose another with -o\n", *out)
		return exitUsage
	}
	in, err := input(path, stderr)
	in.Warnings = policy.WarningPolicy
	if err != nil {
		fmt.Fprintf(stderr, "runescript: %v\n", err)
		return exitUsage
	}
	if *target == "wasm" {
		prog, diags, err := driver.CheckWASMInput(in)
		if len(diags) > 0 {
			report(stderr, diags)
			return exitCompileError
		}
		if err == nil {
			err = wasmbuild.Build(prog, *out, assets)
		}
		if err != nil {
			fmt.Fprintf(stderr, "runescript: %v\n", err)
			return exitUsage
		}
		return 0
	}
	if nativeTarget {
		return buildNative(in, *arch, *out, *target == "native", *simd, asmgen.LinkOptions{
			CUDA: *cuda, ExternLibc: *externLibc, Compiler: *cc,
		}, stderr)
	}
	if *target == "dex" {
		return buildMachine(in, "DEX", dexgen.Emit, func(dex []byte) error {
			return os.WriteFile(*out, dex, 0o644)
		}, stderr)
	}
	if *target == "apk" {
		emit := func(p *ir.Program) (dexgen.APKImage, error) { return dexgen.EmitAPK(p, *androidDEXLimit) }
		return buildMachine(in, "APK", emit, func(image dexgen.APKImage) error {
			android.JNISymbols = image.JNISymbols
			android.Internet = image.Internet
			return androidbuild.Build(image.DEX, *out, android)
		}, stderr)
	}
	if boardTarget {
		return buildBoard(in, *board, format, *out, stderr)
	}
	opts := jsgen.Options{Version: Version}
	if *sourceMap {
		opts.SourceMap = true
		opts.File = filepath.Base(*out)
		opts.MapURL = opts.File + ".map"
		opts.SourcePath = mapSourcePath(in.Dir, filepath.Dir(*out))
	}
	built, diags, err := jsbuild.BuildMapInput(in, opts)
	js := built.JS
	if diags != nil {
		report(stderr, diags)
		return exitCompileError
	}
	if err != nil {
		fmt.Fprintf(stderr, "runescript: %v\n", err)
		var pe *os.PathError
		if errors.As(err, &pe) {
			return exitUsage // unreadable entry file
		}
		return exitCompileError // internal compiler error
	}
	if *minify {
		js, built.Map, err = jsopt.Minify(js, built.Map)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return exitCompileError
		}
		if *sourceMap {
			js = append(js, "//# sourceMappingURL="+opts.MapURL+"\n"...)
		}
	}
	if err := os.WriteFile(*out, js, 0o644); err != nil {
		fmt.Fprintf(stderr, "runescript: %v\n", err)
		return exitUsage
	}
	if *sourceMap {
		if err := os.WriteFile(*out+".map", built.Map, 0o644); err != nil {
			fmt.Fprintf(stderr, "runescript: %v\n", err)
			return exitUsage
		}
	}
	return 0
}

func buildMachine[T any](in driver.Input, target string, emit func(*ir.Program) (T, error), write func(T) error, stderr io.Writer) int {
	info, ds, err := driver.CheckInput(in)
	if len(ds) != 0 {
		report(stderr, ds)
		return exitCompileError
	}
	if err != nil {
		fmt.Fprintf(stderr, "runescript: %v\n", err)
		return exitUsage
	}
	if ds := info.NonBoardDiagnostics(); len(ds) != 0 {
		report(stderr, ds)
		return exitCompileError
	}
	if ds := info.InlineNativeDiagnostics(target); len(ds) != 0 {
		report(stderr, ds)
		return exitCompileError
	}
	image, err := emit(ir.Lower(info))
	if err != nil {
		var d *diagnostics.Diagnostic
		if errors.As(err, &d) {
			report(stderr, []*diagnostics.Diagnostic{d})
		} else {
			fmt.Fprintf(stderr, "runescript: %v\n", err)
		}
		return exitCompileError
	}
	if err := write(image); err != nil {
		fmt.Fprintf(stderr, "runescript: %v\n", err)
		return exitUsage
	}
	return 0
}

func buildNative(in driver.Input, arch, output string, link, simd bool, options asmgen.LinkOptions, stderr io.Writer) int {
	info, ds, err := driver.CheckInput(in)
	if len(ds) > 0 {
		report(stderr, ds)
		return exitCompileError
	}
	if err != nil {
		fmt.Fprintf(stderr, "runescript: %v\n", err)
		return exitUsage
	}
	name, dialect := asmgen.InlineArchitecture(arch)
	if ds := info.NonBoardDiagnostics(); len(ds) != 0 {
		report(stderr, ds)
		return exitCompileError
	}
	if ds := info.InlineAsmDiagnostics(name, dialect); len(ds) != 0 {
		report(stderr, ds)
		return exitCompileError
	}
	program := ir.LowerWithoutStatementSpans(info)
	if link {
		native, emitErr := asmgen.EmitNative(program, arch, simd)
		if emitErr != nil {
			return reportCompileError(stderr, emitErr)
		}
		err = asmgen.LinkNative(native, output, options)
	} else {
		asm, emitErr := asmgen.EmitWithSIMD(program, arch, simd)
		if emitErr != nil {
			return reportCompileError(stderr, emitErr)
		}
		err = os.WriteFile(output, asm, 0o644)
	}
	if err != nil {
		fmt.Fprintf(stderr, "runescript: %v\n", err)
		return exitUsage
	}
	return 0
}

func reportCompileError(stderr io.Writer, err error) int {
	var d *diagnostics.Diagnostic
	if errors.As(err, &d) {
		report(stderr, []*diagnostics.Diagnostic{d})
	} else {
		fmt.Fprintf(stderr, "runescript: %v\n", err)
	}
	return exitCompileError
}

// mapSourcePath returns how a source map in outDir names a source file
// whose diagnostics name is relative to dir (or absolute): relative to
// outDir, with '/' separators.
func mapSourcePath(dir, outDir string) func(string) string {
	return func(name string) string {
		path := filepath.FromSlash(name)
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		from, err1 := filepath.Abs(outDir)
		abs, err2 := filepath.Abs(path)
		if err1 != nil || err2 != nil {
			return name
		}
		rel, err := filepath.Rel(from, abs)
		if err != nil {
			return filepath.ToSlash(abs)
		}
		return filepath.ToSlash(rel)
	}
}

// same reports whether paths a and b name the same file.
func same(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

func report(w io.Writer, diags []*diagnostics.Diagnostic) {
	color := colored(w)
	for _, d := range diags {
		fmt.Fprint(w, diagnostics.RenderColor(d, color))
	}
}

// stdin is the standard input of programs that run; tests replace it.
var stdin io.Reader = os.Stdin

// colorMode is the --color setting of the command being run.
var colorMode = term.Auto

// colored reports whether output to w is colored: w must be a terminal
// (or --color=always).
func colored(w io.Writer) bool {
	f, _ := w.(*os.File)
	return term.Color(colorMode, f)
}
