package boardgen

import (
	"fmt"
	"strings"

	"github.com/AurielSolaris/runescript/internal/boards"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
)

func rp2Runtime(b boards.Board, chip string) string {
	p := b.Serial
	pins := fmt.Sprintf("#define UART_TX_PIN %d\n#define UART_RX_PIN %d\n"+
		"#define SPI_RX_PIN %d\n#define SPI_CS_PIN %d\n#define SPI_SCK_PIN %d\n#define SPI_TX_PIN %d\n"+
		"#define I2C_SDA_PIN %d\n#define I2C_SCL_PIN %d\n",
		p.UARTTX, p.UARTRX, p.SPIRX, p.SPICS, p.SPISCK, p.SPITX, p.I2CSDA, p.I2CSCL)
	return chip + pins + rp2Registers + "\n" +
		strings.Replace(rp2Startup, "/* BOARD_RUNTIME */", rp2GPIO+"\n"+rp2Peripherals+"\n"+rp2Interrupts, 1)
}

const peripheralClockHz = 12000000

func peripheralError(call *ir.CallNative, format string, args ...any) error {
	return diagnostics.New(diagnostics.TargetPeripheral, call.Site, format, args...)
}

func constRange(call *ir.CallNative, arg int, name string, min, max int64) (int64, error) {
	v, ok := concrete(call.Args[arg]).(*ir.IntConst)
	if !ok || v.Value < min || v.Value > max {
		return 0, peripheralError(call, "%s must be a compile-time integer from %d through %d", name, min, max)
	}
	return v.Value, nil
}

func spiDivisor(hz int64) (prescale, rate int64) {
	var best int64
	for divider := int64(2); divider <= 254; divider += 2 {
		// Round up so the actual SCK does not exceed the requested limit.
		cycles := (peripheralClockHz + hz*divider - 1) / (hz * divider)
		combined := divider * cycles
		if cycles <= 256 && (best == 0 || combined < best) {
			prescale, rate, best = divider, cycles-1, combined
		}
	}
	return prescale, rate
}

func (f *function) peripheral(call *ir.CallNative) (string, error) {
	switch call.Func.Package + "." + call.Func.Name {
	case "uart.configure":
		baud, err := constRange(call, 0, "baud rate", 300, 750000)
		if err != nil {
			return "", err
		}
		div64 := (4*peripheralClockHz + baud/2) / baud
		return fmt.Sprintf("rune_uart_configure(%d, %d)", div64/64, div64%64), nil
	case "spi.configure":
		hz, err := constRange(call, 0, "SPI clock limit in Hz", 185, 6000000)
		if err != nil {
			return "", err
		}
		mode, err := constRange(call, 1, "SPI mode", 0, 3)
		if err != nil {
			return "", err
		}
		prescale, rate := spiDivisor(hz)
		return fmt.Sprintf("rune_spi_configure(%d, %d, %d)", prescale, rate, mode), nil
	case "pwm.configure", "pwm.write", "interrupts.watch", "interrupts.unwatch", "interrupts.take":
		return f.pinPeripheral(call)
	case "uart.write":
		return f.peripheralCall(call, "rune_uart_write", [][2]int64{{0, 255}})
	case "spi.transfer":
		return f.peripheralCall(call, "rune_spi_transfer", [][2]int64{{0, 255}})
	case "i2c.writeByte":
		return f.peripheralCall(call, "rune_i2c_write", [][2]int64{{8, 0x77}, {0, 255}})
	case "i2c.readByte":
		return f.peripheralCall(call, "rune_i2c_read", [][2]int64{{8, 0x77}})
	case "i2c.readRegister":
		return f.peripheralCall(call, "rune_i2c_read_register", [][2]int64{{8, 0x77}, {0, 255}})
	case "uart.read":
		return "rune_uart_read()", nil
	case "i2c.configure":
		return "rune_i2c_configure()", nil
	default:
		return "", peripheralError(call, "unsupported peripheral operation %s.%s", call.Func.Package, call.Func.Name)
	}
}

func (f *function) peripheralCall(call *ir.CallNative, name string, ranges [][2]int64) (string, error) {
	args := make([]string, len(call.Args))
	for i, arg := range call.Args {
		r := ranges[i]
		if v, ok := concrete(arg).(*ir.IntConst); ok && (v.Value < r[0] || v.Value > r[1]) {
			return "", peripheralError(call, "%s argument %d must be from %d through %d", call.Func.Name, i+1, r[0], r[1])
		}
		value, err := f.value(arg)
		if err != nil {
			return "", err
		}
		args[i] = value
	}
	return fmt.Sprintf("%s(%s)", name, strings.Join(args, ", ")), nil
}

func (f *function) pinPeripheral(call *ir.CallNative) (string, error) {
	pin, err := f.pin(call.Args[0], call.Site)
	if err != nil {
		return "", err
	}
	if call.Func.Package == "interrupts" {
		if !pin.Input {
			return "", peripheralError(call, "%s GP%d does not support GPIO interrupts", f.board.ID, pin.Number)
		}
		if call.Func.Name == "take" || call.Func.Name == "unwatch" {
			return fmt.Sprintf("rune_irq_%s(%d)", call.Func.Name, pin.Number), nil
		}
		edges, ok := concrete(call.Args[1]).(*ir.IntConst)
		if !ok || (edges.Value != 4 && edges.Value != 8 && edges.Value != 12) {
			return "", peripheralError(call, "edges must be interrupts.falling, interrupts.rising or interrupts.both")
		}
		return fmt.Sprintf("rune_irq_watch(%d, %d)", pin.Number, edges.Value), nil
	}
	if !pin.Output {
		return "", peripheralError(call, "%s GP%d does not support PWM output", f.board.ID, pin.Number)
	}
	if call.Func.Name == "write" {
		if v, ok := concrete(call.Args[1]).(*ir.IntConst); ok && v.Value > 65535 {
			return "", peripheralError(call, "PWM level must fit in 16 bits")
		}
		level, err := f.value(call.Args[1])
		return fmt.Sprintf("rune_pwm_write(%d, %s)", pin.Number, level), err
	}
	divisor, err := constRange(call, 1, "PWM clock divisor", 1, 255)
	if err != nil {
		return "", err
	}
	period, err := constRange(call, 2, "PWM period in counts", 2, 65535)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("rune_pwm_configure(%d, %d, %d)", pin.Number, divisor, period), nil
}
