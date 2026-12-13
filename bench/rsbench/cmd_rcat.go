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
	tc, err := setup(false)
	if err != nil {
		return err
	}
	defer tc.Close()

	var handwritten, compiled string
	if includeASM {
		source, err := os.ReadFile(filepath.Join(tc.Root, "examples", "rcat.asm"))
		if err != nil {
			return err
		}
		handwritten = filepath.Join(tc.Work, "rcat-handwritten")
		if err := asmgen.Link(source, handwritten); err != nil {
			return err
		}
		compiled = filepath.Join(tc.Work, "rcat-asm")
		sourcePath := filepath.Join(tc.Root, "examples", "rcat.rsc")
		cmd := exec.Command(tc.RuneScript, "build", "--target", "native", "-o", compiled, sourcePath)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("compiling rcat for NASM: %w: %s", err, output)
		}
	}

	pattern := make([]byte, 256)
	for i := range pattern {
		pattern[i] = byte(i)
	}
	fmt.Fprintf(w, "rcat (%s) vs %s on %s/%s. Median of %d runs, including process startup and stdout pipe drain.\n\n",
		tc.RSVersion, firstLine(string(version)), runtime.GOOS, runtime.GOARCH, *runs)
	fmt.Fprint(w, "| Workload | Bytes | rcat (ms) | GNU cat (ms) |")
	if includeASM {
		fmt.Fprint(w, " Compiler rcat-asm (ms) | Handwritten NASM (ms) |")
	}
	fmt.Fprintln(w)
	divider := "|---|---:|---:|---:|"
	if includeASM {
		divider += "---:|---:|"
	}
	fmt.Fprintln(w, divider)

	rcat := filepath.Join(tc.Root, "examples", "rcat.rsc")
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
		commands := [][]string{
			append([]string{tc.RuneScript, "run", rcat}, operands...),
			append([]string{exe}, operands...),
		}
		if includeASM {
			commands = append(commands, append([]string{compiled}, operands...), append([]string{handwritten}, operands...))
		}

		run := func(argv []string, out io.Writer) (Sample, error) {
			cmd := exec.Command(argv[0], argv[1:]...)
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
