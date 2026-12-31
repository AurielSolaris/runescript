package boardgen

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AurielSolaris/runescript/internal/checker"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/ir"
)

func checked(t *testing.T, source string) *checker.Info {
	t.Helper()
	info, ds, err := driver.CheckInput(driver.Memory("board.rsc", []byte(source)))
	if len(ds) != 0 || err != nil {
		t.Fatalf("check: %v %v", ds, err)
	}
	return info
}

func diagnostic(t *testing.T, err error, code diagnostics.Code, message string) {
	t.Helper()
	var d *diagnostics.Diagnostic
	if !errors.As(err, &d) || d.Code != code || d.Span.Start.File == nil || !strings.Contains(d.Message, message) {
		t.Fatalf("wanted %s containing %q, got %v", code, message, err)
	}
}

func TestSelectionAndGPIO(t *testing.T) {
	const template = `package test;
use "std:boards" as targets;
use "std:gpio" as pins;
protected int main() {
    targets.compile("pico");
    pins.autoconf();
    pins.configure(0, pins.pullUp);
    bool value = pins.read(0);
    pins.write(pins.led(), value && targets.isTarget("pico"));
    return 0;
}`
	info := checked(t, template)
	p := ir.Lower(info)
	if p.Board != "pico" || len(p.Entry.Body.Stmts) != 5 {
		t.Fatalf("target declaration did not lower to metadata: %q, %d statements", p.Board, len(p.Entry.Body.Stmts))
	}
	plan, err := Prepare(info, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, snippet := range []string{"rune_gpio_configure(25, 1)", "rune_gpio_configure(0, 2)", "rune_gpio_read(0)", "rune_gpio_write(25,"} {
		if !strings.Contains(plan.source, snippet) {
			t.Errorf("missing lowered operation %q", snippet)
		}
	}
	_, err = Prepare(info, "pico-w")
	diagnostic(t, err, diagnostics.TargetBoard, "conflicts")

	plain := checked(t, `package test; protected int main() { return 0; }`)
	_, err = Prepare(plain, "")
	diagnostic(t, err, diagnostics.TargetBoard, "no board selected")
	_, err = Prepare(plain, "pico2-w")
	diagnostic(t, err, diagnostics.TargetBoard, "unknown board")
	if _, err := Prepare(plain, "pico"); err != nil {
		t.Fatal(err)
	}
}

func TestTargetValidation(t *testing.T) {
	for _, tc := range []struct {
		name, body, message string
		code                diagnostics.Code
	}{
		{"power rail position", "gpio.write(36, true);", "GP36", diagnostics.TargetGPIO},
		{"reserved pin", "gpio.configure(23, gpio.output);", "GP23", diagnostics.TargetGPIO},
		{"signed pin", "gpio.configure(-1, gpio.output);", "GP-1", diagnostics.TargetGPIO},
		{"unsupported pull", "gpio.configure(gpio.led(), gpio.pullDown);", "does not support GPIO mode", diagnostics.TargetGPIO},
		{"unsupported input", "if (gpio.read(gpio.led())) { return 1; }", "does not support digital input", diagnostics.TargetGPIO},
		{"invalid mode", "gpio.configure(0, 8);", "compile-time constant", diagnostics.TargetGPIO},
		{"dynamic mode", "int m = gpio.output; gpio.configure(0, m);", "compile-time constant", diagnostics.TargetGPIO},
		{"dynamic pin", "int pin = 0; gpio.write(pin, true);", "compile-time GPIO number", diagnostics.TargetGPIO},
		{"host runtime", "trace(1);", "no console runtime", diagnostics.TargetBoard},
		{"typed null", "int x; return x;", "typed nulls", diagnostics.TargetBoard},
		{"recursion", "return main();", "recursion", diagnostics.TargetBoard},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := checked(t, "package test; use \"std:gpio\"; protected int main() { "+tc.body+" return 0; }")
			_, err := Prepare(info, "pico")
			diagnostic(t, err, tc.code, tc.message)
		})
	}
}

func TestMissingToolchain(t *testing.T) {
	info := checked(t, `package test; protected int main() { return 0; }`)
	plan, err := Prepare(info, "pico")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	_, err = plan.Build(Assembly)
	diagnostic(t, err, diagnostics.TargetBoard, "missing clang")
}

func TestStackLimit(t *testing.T) {
	plan, err := Prepare(checked(t, `package test; protected int main() { return 0; }`), "pico")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "firmware.su")
	for _, tc := range []struct {
		report, want string
	}{
		{"firmware.c:2:main\t16\tstatic\n", ""},
		{"firmware.c:2:main\t8192\tstatic\n", "exceeding"},
		{"firmware.c:2:main\t16\tdynamic\n", "cannot bound"},
	} {
		if err := os.WriteFile(path, []byte(tc.report), 0o600); err != nil {
			t.Fatal(err)
		}
		err := plan.checkStack(dir)
		if tc.want != "" {
			diagnostic(t, err, diagnostics.TargetBoard, tc.want)
		} else if err != nil {
			t.Fatal(err)
		}
	}
}

func TestCrossArtifacts(t *testing.T) {
	if _, err := exec.LookPath("clang"); err != nil {
		t.Skip("requires LLVM Clang with ARM support")
	}
	source, err := os.ReadFile("../../examples/boards/pico-blink.rsc")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Prepare(checked(t, string(source)), "")
	if err != nil {
		t.Fatal(err)
	}
	assembly, err := plan.Build(Assembly)
	// Clang can spell the shared Armv6-M instruction set as cortex-m0.
	if err != nil || !bytes.Contains(assembly, []byte("cortex-m0")) ||
		!bytes.Contains(assembly, []byte("rune_reset:")) {
		t.Fatalf("missing Armv6-M assembly or reset entry: %v", err)
	}
	t.Run("relocatable", func(t *testing.T) {
		obj := armELF(t, plan, Object, elf.ET_REL)
		if obj.Section(".vectors") == nil || obj.Section(".rel.vectors") == nil {
			t.Fatal("object lacks vector table relocations")
		}
	})
	t.Run("linked SRAM image", func(t *testing.T) {
		if _, err := exec.LookPath("ld.lld"); err != nil {
			t.Skip("requires LLVM LLD")
		}
		image := armELF(t, plan, ELF, elf.ET_EXEC)
		sram := uint64(plan.board.SRAMStart)
		top := sram + uint64(plan.board.SRAMBytes)
		limit := top - uint64(plan.board.StackBytes)
		vectors := image.Section(".vectors")
		if vectors == nil || vectors.Addr != sram || vectors.Size != 48*4 {
			t.Fatalf("invalid vector table: %+v", vectors)
		}
		data, err := vectors.Data()
		if err != nil {
			t.Fatal(err)
		}
		if image.Entry&1 != 1 || binary.LittleEndian.Uint32(data[0:4]) != uint32(top) ||
			binary.LittleEndian.Uint32(data[4:8]) != uint32(image.Entry) {
			t.Fatalf("wrong reset vector: %x; ELF entry %#x", data[:8], image.Entry)
		}
		executable := false
		for _, seg := range image.Progs {
			if seg.Type != elf.PT_LOAD {
				continue
			}
			if seg.Vaddr < sram || seg.Vaddr+seg.Memsz > limit || seg.Vaddr != seg.Paddr {
				t.Fatalf("unexpected SRAM load segment: %+v", seg.ProgHeader)
			}
			entry := image.Entry &^ 1
			executable = executable || seg.Flags&elf.PF_X != 0 && entry >= seg.Vaddr && entry < seg.Vaddr+seg.Memsz
		}
		if !executable || image.Section(".dynamic") != nil {
			t.Fatal("expected a freestanding executable entry")
		}
		bad := *plan
		bad.board.StackBytes = bad.board.SRAMBytes - 64
		_, err = bad.Build(ELF)
		diagnostic(t, err, diagnostics.TargetBoard, "firmware exceeds SRAM available")
	})
}

func armELF(t *testing.T, plan *Plan, format Format, kind elf.Type) *elf.File {
	t.Helper()
	data, err := plan.Build(format)
	if err != nil {
		t.Fatal(err)
	}
	image, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { image.Close() })
	if image.Class != elf.ELFCLASS32 || image.Data != elf.ELFDATA2LSB || image.Machine != elf.EM_ARM || image.Type != kind {
		t.Fatalf("unexpected artifact file header: %+v", image.FileHeader)
	}
	return image
}
