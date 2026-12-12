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
)

func cmdRcat(fs *flag.FlagSet, args []string, w io.Writer) error {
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

	pattern := make([]byte, 256)
	for i := range pattern {
		pattern[i] = byte(i)
	}
	fmt.Fprintf(w, "rcat (%s) vs %s on %s/%s. Median of %d runs, including process startup and stdout pipe drain.\n\n",
		tc.RSVersion, firstLine(string(version)), runtime.GOOS, runtime.GOARCH, *runs)
	fmt.Fprintln(w, "| Workload | Bytes | rcat (ms) | GNU cat (ms) |")
	fmt.Fprintln(w, "|---|---:|---:|---:|")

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
		samples := [2][]Sample{}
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
		fmt.Fprintf(w, "| %s | %d | %.3f | %.3f |\n", work.name, work.size, stats(samples[0]).Median, stats(samples[1]).Median)
	}
	return nil
}
