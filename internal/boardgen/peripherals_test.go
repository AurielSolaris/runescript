package boardgen

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"os/exec"
	"strings"
	"testing"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
)

const peripheralProgram = `package peripherals;
use "std:gpio";
use "std:uart";
use "std:spi";
use "std:i2c";
use "std:pwm";
use "std:interrupts";

protected int main() {
    gpio.configure(2, gpio.pullUp);
    interrupts.watch(2, interrupts.both);
    pwm.configure(8, 12, 1000);
    pwm.write(8, 500);
    uart.configure(115200);
    spi.configure(1000000, 0);
    i2c.configure();
    uart.write(spi.transfer(42));
    int received = uart.read();
    bool wrote = i2c.writeByte(80, 0);
    int direct = i2c.readByte(80);
    int indexed = i2c.readRegister(80, 0);
    if (received >= 0 && wrote && direct == indexed && interrupts.take(2) != 0) {
        pwm.write(8, 0);
    }
    return 0;
}`

func TestPeripheralLowering(t *testing.T) {
	info := checked(t, peripheralProgram)
	plan, err := Prepare(info, "pico")
	if err != nil {
		t.Fatal(err)
	}
	for _, snippet := range []string{
		"rune_uart_configure(6, 33)", "rune_spi_configure(2, 5, 0)", "rune_i2c_configure()",
		"rune_i2c_read_register(t", "rune_pwm_configure(8, 12, 1000)",
		"rune_pwm_write(8,", "rune_irq_watch(2, 12)", "rune_irq_take(2)",
	} {
		if !strings.Contains(plan.source, snippet) {
			t.Errorf("missing lowered operation %q", snippet)
		}
	}
}

func TestPeripheralDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		board, pkg, stmt, message string
		code                      diagnostics.Code
	}{
		{"pico-w", "gpio", "gpio.autoconf();", "onboard LED", diagnostics.TargetGPIO},
		{"pico2", "gpio", "gpio.configure(0, gpio.pullDown);", "does not support GPIO mode", diagnostics.TargetGPIO},
		{"pico", "uart", "uart.configure(0);", "baud rate", diagnostics.TargetPeripheral},
		{"pico", "uart", "uart.write(256);", "argument 1", diagnostics.TargetPeripheral},
		{"pico", "spi", "spi.configure(1000000, 4);", "SPI mode", diagnostics.TargetPeripheral},
		{"pico", "i2c", "i2c.readByte(120);", "8 through 119", diagnostics.TargetPeripheral},
		{"pico", "pwm", "pwm.configure(2, 0, 100);", "clock divisor", diagnostics.TargetPeripheral},
		{"pico", "pwm", "pwm.configure(2, 1, 65536);", "period", diagnostics.TargetPeripheral},
		{"pico", "interrupts", "interrupts.watch(25, interrupts.rising);", "does not support GPIO interrupts", diagnostics.TargetPeripheral},
		{"pico", "interrupts", "interrupts.watch(2, 1);", "edges must be", diagnostics.TargetPeripheral},
	} {
		t.Run(tc.board+"/"+tc.stmt, func(t *testing.T) {
			info := checked(t, `package test; use "std:`+tc.pkg+`"; protected int main() { `+tc.stmt+` return 0; }`)
			_, err := Prepare(info, tc.board)
			diagnostic(t, err, tc.code, tc.message)
		})
	}
}

func TestSpiDivisor(t *testing.T) {
	for _, hz := range []int64{185, 400, 10000, 100000, 900123, 1000000, 5999999, 6000000} {
		p, r := spiDivisor(hz)
		best := p * (r + 1)
		if p < 2 || p > 254 || p&1 != 0 || r < 0 || r > 255 || best*hz < peripheralClockHz {
			t.Fatalf("invalid frequency divider for %d Hz: %d, %d", hz, p, r)
		}
		for d := int64(2); d <= 254; d += 2 {
			for n := int64(1); n <= 256; n++ {
				if d*n*hz >= peripheralClockHz && d*n < best {
					t.Fatalf("%d Hz divider %d can improve on %d", hz, d*n, best)
				}
			}
		}
	}
}

func TestPeripheralCrossTargets(t *testing.T) {
	if _, err := exec.LookPath("clang"); err != nil {
		t.Skip("requires LLVM Clang with ARM support")
	}
	info := checked(t, peripheralProgram)
	for _, tc := range []struct {
		id           string
		cpu          []byte
		vectors, irq int
		stack        uint32
	}{
		{"pico", []byte("cortex-m0"), 48, 13, 0x20042000},
		{"pico-w", []byte("cortex-m0"), 48, 13, 0x20042000},
		{"pico2", []byte("cortex-m33"), 68, 21, 0x20082000},
	} {
		t.Run(tc.id, func(t *testing.T) {
			plan, err := Prepare(info, tc.id)
			if err != nil {
				t.Fatal(err)
			}
			code, err := plan.Build(Assembly)
			if err != nil || !bytes.Contains(code, tc.cpu) {
				t.Fatalf("expected %s assembly: %v", tc.cpu, err)
			}
			armELF(t, plan, Object, elf.ET_REL)
			if _, err := exec.LookPath("ld.lld"); err != nil {
				t.Skip("requires LLVM LLD for SRAM ELF")
			}
			image := armELF(t, plan, ELF, elf.ET_EXEC)
			section := image.Section(".vectors")
			if section == nil {
				t.Fatal("missing vector table")
			}
			data, err := section.Data()
			if err != nil || len(data) != 4*tc.vectors {
				t.Fatalf("bad vector table (%d bytes): %v", len(data), err)
			}
			entry := func(slot int) uint32 { return binary.LittleEndian.Uint32(data[slot*4:]) }
			if entry(0) != tc.stack || entry(1) != uint32(image.Entry) || entry(16+tc.irq) == entry(2) {
				t.Fatal("incorrect stack, reset entry, or GPIO IRQ vector")
			}
			for _, reg := range []string{"rune_reset", "rune_gpio_irq"} {
				syms, err := image.Symbols()
				if err != nil {
					t.Fatal(err)
				}
				var found bool
				for _, sym := range syms {
					found = found || sym.Name == reg
				}
				if !found {
					t.Errorf("missing %s", reg)
				}
			}
		})
	}
}
