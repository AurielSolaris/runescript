package tests

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/AurielSolaris/runescript/internal/asmgen"
	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/ir"
)

func TestRcat(t *testing.T) {
	src := read(t, "../examples/rcat.rsc")
	handwritten := read(t, "../examples/rcat.asm")
	dir := t.TempDir()
	t.Chdir(dir)
	binary := string(bytes.Repeat([]byte{0, 0x80, 0xff, '\r', '\n'}, 18000))
	for name, contents := range map[string]string{"a": binary, "b": "last", "-file": "dash"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name       string
		args       []string
		in, out    string
		errContain string
		code       int
	}{
		{name: "stdin", in: binary, out: binary},
		{name: "operands in order", args: []string{"-u", "a", "-", "b", "-"}, in: "pipe", out: binary + "pipelast"},
		{name: "end of options", args: []string{"-u", "--", "-file"}, out: "dash"},
		{name: "continues after missing file", args: []string{"missing", "b"}, out: "last", errContain: "no such file or directory", code: 1},
		{name: "rejects directory", args: []string{"."}, errContain: "is a directory", code: 1},
		{name: "rejects option", args: []string{"-x"}, errContain: "invalid option: -x", code: 1},
	}
	check := func(t *testing.T, run func([]string, string) envRun) {
		t.Helper()
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got := run(tc.args, tc.in)
				if got.stdout != tc.out || got.code != tc.code {
					t.Errorf("got %d stdout bytes and status %d, want %d bytes and status %d", len(got.stdout), got.code, len(tc.out), tc.code)
				}
				if tc.errContain == "" && got.stderr != "" || tc.errContain != "" && !strings.Contains(got.stderr, tc.errContain) {
					t.Errorf("stderr %q, expected substring %q", got.stderr, tc.errContain)
				}
			})
		}
	}
	t.Run("interpreter", func(t *testing.T) {
		check(t, func(args []string, stdin string) envRun {
			var out, errOut strings.Builder
			in := driver.Memory("rcat.rsc", src)
			in.Args, in.Stdin, in.Stderr = args, strings.NewReader(stdin), &errOut
			code, diags, err := driver.RunInput(in, &out)
			if len(diags) != 0 || err != nil {
				t.Fatalf("rcat: %v %v", diags, err)
			}
			return envRun{stdout: out.String(), stderr: errOut.String(), code: code}
		})
	})
	t.Run("javascript", func(t *testing.T) {
		executable := node(t)
		module := compileJS(t, src)
		check(t, func(args []string, stdin string) envRun {
			var out, errOut strings.Builder
			cmd := exec.Command(executable, append([]string{module}, args...)...)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(stdin), &out, &errOut
			code := 0
			if err := cmd.Run(); err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				code = exit.ExitCode()
			}
			return envRun{stdout: out.String(), stderr: errOut.String(), code: code}
		})
	})
	t.Run("nasm", func(t *testing.T) {
		if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
			t.Skip("native linking requires Linux amd64")
		}
		for _, tool := range []string{"nasm", "cc"} {
			if _, err := exec.LookPath(tool); err != nil {
				t.Skipf("%s is unavailable", tool)
			}
		}
		info, diagnostics, err := driver.CheckInput(driver.Memory("rcat.rsc", src))
		if len(diagnostics) != 0 || err != nil {
			t.Fatalf("checking rcat: %v %v", diagnostics, err)
		}
		generated, err := asmgen.Emit(ir.LowerWithoutStatementSpans(info))
		if err != nil {
			t.Fatal(err)
		}
		for _, impl := range []struct {
			name string
			code []byte
		}{{"compiled", generated}, {"handwritten", handwritten}} {
			t.Run(impl.name, func(t *testing.T) {
				executable := filepath.Join(t.TempDir(), "rcat")
				if err := asmgen.Link(impl.code, executable); err != nil {
					t.Fatal(err)
				}
				run := func(args []string, stdin string) envRun {
					var out, errOut strings.Builder
					cmd := exec.Command(executable, args...)
					cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(stdin), &out, &errOut
					code := 0
					if err := cmd.Run(); err != nil {
						var exit *exec.ExitError
						if !errors.As(err, &exit) {
							t.Fatal(err)
						}
						code = exit.ExitCode()
					}
					return envRun{stdout: out.String(), stderr: errOut.String(), code: code}
				}
				check(t, run)
				t.Run("large binary input", func(t *testing.T) {
					payload := strings.Repeat(binary, 48)
					got := run(nil, payload)
					if got.code != 0 || got.stderr != "" || got.stdout != payload {
						t.Fatalf("streamed %d of %d bytes, status %d: %s", len(got.stdout), len(payload), got.code, got.stderr)
					}
				})
				t.Run("write error", func(t *testing.T) {
					full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
					if err != nil {
						t.Skip(err)
					}
					defer full.Close()
					cmd := exec.Command(executable, "a", "missing")
					var stderr strings.Builder
					cmd.Stdout, cmd.Stderr = full, &stderr
					var exit *exec.ExitError
					if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 1 {
						t.Fatalf("write failure: %v", err)
					}
					if want := "rcat: io.stream.write: cannot write standard output\n"; stderr.String() != want {
						t.Fatalf("stderr %q, expected %q", stderr.String(), want)
					}
				})
			})
		}
	})

}
