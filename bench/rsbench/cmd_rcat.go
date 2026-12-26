package main

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/AurielSolaris/runescript/internal/asmgen"
)

func cmdRcat(fs *flag.FlagSet, args []string, w io.Writer) error {
	return benchmarkRcat(fs, args, w, false)
}

func cmdRcatASM(fs *flag.FlagSet, args []string, w io.Writer) error {
	return benchmarkRcat(fs, args, w, true)
}

func benchmarkRcat(fs *flag.FlagSet, args []string, w io.Writer, includeASM bool) error {
	runs := fs.Int("runs", 10, "timed runs per implementation")
	cat := fs.String("cat", "cat", "path to GNU cat")
	x86 := fs.Bool("x86", false, "include JavaScript and all four native configurations")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *runs < 1 || fs.NArg() != 0 {
		return fmt.Errorf("expected a positive -runs value and no operands")
	}
	exe, err := exec.LookPath(*cat)
	if err != nil {
		return err
	}
	version, err := exec.Command(exe, "--version").Output()
	if err != nil || !strings.Contains(string(version), "GNU coreutils") {
		return fmt.Errorf("%q must be GNU cat", *cat)
	}
	tc, err := setup(*x86)
	if err != nil {
		return err
	}
	defer tc.Close()

	includeASM = includeASM || *x86
	rcat := filepath.Join(tc.Root, "examples", "rcat.rsc")
	commands := [][]string{{tc.RuneScript, "run", rcat}}
	lanes := []string{"RuneScript VM"}
	if *x86 {
		js := filepath.Join(tc.Work, "rcat.mjs")
		if err := tc.BuildRS(rcat, js); err != nil {
			return err
		}
		commands = append(commands, []string{tc.Node, js})
		lanes = append(lanes, "JS")
	}
	commands = append(commands, []string{exe})
	lanes = append(lanes, "GNU cat")
	if includeASM {
		source, err := os.ReadFile(filepath.Join(tc.Root, "examples", "rcat.asm"))
		if err != nil {
			return err
		}
		handwritten := filepath.Join(tc.Work, "rcat-handwritten")
		if err := asmgen.Link(source, handwritten); err != nil {
			return err
		}
		for i, impl := range nativeImplementations {
			if i > 0 && !*x86 {
				break
			}
			compiled := filepath.Join(tc.Work, "rcat-"+impl.name)
			args := []string{"build", "--target", "native", "--arch", impl.arch, "-o", compiled}
			if impl.simd {
				args = append(args, "--simd")
			}
			cmd := exec.Command(tc.RuneScript, append(args, rcat)...)
			if output, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("compiling rcat for %s: %w: %s", impl.name, err, output)
			}
			commands = append(commands, []string{compiled})
			lanes = append(lanes, impl.label)
		}
		commands = append(commands, []string{handwritten})
		lanes = append(lanes, "Handwritten NASM")
	}

	pattern := make([]byte, 256)
	for i := range pattern {
		pattern[i] = byte(i)
	}
	fmt.Fprintf(w, "rcat (%s) vs %s on %s/%s. Median of %d runs, including process startup and stdout pipe drain.\n\n",
		tc.RSVersion, firstLine(string(version)), runtime.GOOS, runtime.GOARCH, *runs)
	fmt.Fprintln(w, "| Workload | Bytes | "+strings.Join(lanes, " | ")+" |")
	fmt.Fprintln(w, "|---|---:|"+strings.Repeat("---:|", len(lanes)))

	for _, work := range []struct {
		name string
		size int
		pipe bool
	}{
		{"Small cached file", 4 << 10, false},
		{"Large cached file", 16 << 20, false},
		{"Piped stdin", 4 << 20, true},
	} {
		data := bytes.Repeat(pattern, work.size/len(pattern))
		input := filepath.Join(tc.Work, "payload.bin")
		operands := []string{input}
		if work.pipe {
			operands = []string{"-"}
		} else if err := os.WriteFile(input, data, 0o600); err != nil {
			return err
		}
		run := func(argv []string, out io.Writer) (Sample, error) {
			cmd := exec.Command(argv[0], append(argv[1:], operands...)...)
			cmd.Stdout = out
			if work.pipe {
				cmd.Stdin = bytes.NewReader(data)
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			start := time.Now()
			err := cmd.Run()
			s := Sample{Wall: time.Since(start), PeakRSS: -1}
			if err != nil {
				return s, fmt.Errorf("%s on %s: %w: %s", argv[0], work.name, err, stderr.String())
			}
			if stderr.Len() > 0 {
				return s, fmt.Errorf("%s on %s wrote to stderr: %s", argv[0], work.name, stderr.String())
			}
			return s, nil
		}
		want := sha256.Sum256(data)
		for _, argv := range commands {
			hash := sha256.New()
			if _, err := run(argv, hash); err != nil {
				return err
			}
			if !bytes.Equal(hash.Sum(nil), want[:]) {
				return fmt.Errorf("%s output differs from input on %s", argv[0], work.name)
			}
		}
		samples := make([][]Sample, len(commands))
		for i := 0; i < *runs; i++ {
			for j := range commands {
				k := (i + j) % len(commands)
				s, err := run(commands[k], io.Discard)
				if err != nil {
					return err
				}
				samples[k] = append(samples[k], s)
			}
		}
		fmt.Fprintf(w, "| %s | %d |", work.name, work.size)
		for _, series := range samples {
			fmt.Fprintf(w, " %.3f |", stats(series).Median)
		}
		fmt.Fprintln(w)
	}
	return nil
}
