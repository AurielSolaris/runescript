package boardgen

import (
	_ "embed"
	"fmt"
	"strconv"

	"github.com/AurielSolaris/runescript/internal/boards"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
)

//go:embed rp2/runtime.h
var rp2Startup string

//go:embed rp2/gpio.h
var rp2GPIO string

//go:embed rp2/registers.h
var rp2Registers string

//go:embed rp2/peripherals.h
var rp2Peripherals string

//go:embed rp2/interrupts.h
var rp2Interrupts string

//go:embed rp2/sram.ld
var rp2Linker string

func (f *function) native(call *ir.CallNative) (string, error) {
	switch call.Func.Package {
	case "gpio":
		return f.gpio(call)
	case "uart", "spi", "i2c", "pwm", "interrupts":
		return f.peripheral(call)
	case "boards":
		switch call.Func.Name {
		case "isTarget":
			id, ok := concrete(call.Args[0]).(*ir.StringConst)
			if !ok {
				return "", boardError(call.Site, "boards.isTarget requires a constant board ID")
			}
			if _, ok := boards.Lookup(id.Value); !ok {
				return "", boardError(call.Site, "unknown board %q", id.Value)
			}
			if id.Value == f.board.ID {
				return "1", nil
			}
			return "0", nil
		case "spin":
			x, err := f.value(call.Args[0])
			return "rune_spin(" + x + ")", err
		}
	}
	return "", boardError(call.Site, "std:%s.%s is unsupported on %s", call.Func.Package, call.Func.Name, f.board.ID)
}

func (f *function) gpio(call *ir.CallNative) (string, error) {
	switch call.Func.Name {
	case "led", "autoconf":
		pin, ok := f.board.LED()
		if !ok || !pin.Output {
			return "", diagnostics.New(diagnostics.TargetGPIO, call.Site, "%s has no digital output for an onboard LED", f.board.ID)
		}
		if call.Func.Name == "led" {
			return strconv.Itoa(pin.Number), nil
		}
		return fmt.Sprintf("rune_gpio_configure(%d, %d)", pin.Number, boards.Output), nil
	case "configure", "read", "write":
		pin, err := f.pin(call.Args[0], call.Site)
		if err != nil {
			return "", err
		}
		switch call.Func.Name {
		case "configure":
			m, ok := call.Args[1].(*ir.IntConst)
			if !ok || m.Value < int64(boards.Input) || m.Value > int64(boards.PullDown) {
				return "", diagnostics.New(diagnostics.TargetGPIO, call.Site, "GPIO mode must be gpio.input, gpio.output, gpio.pullUp or gpio.pullDown (a compile-time constant)")
			}
			if !pin.Supports(boards.Mode(m.Value)) {
				return "", diagnostics.New(diagnostics.TargetGPIO, call.Site, "%s GP%d does not support GPIO mode %d", f.board.ID, pin.Number, m.Value)
			}
			return fmt.Sprintf("rune_gpio_configure(%d, %d)", pin.Number, m.Value), nil
		case "read":
			if !pin.Input {
				return "", diagnostics.New(diagnostics.TargetGPIO, call.Site, "%s GP%d does not support digital input", f.board.ID, pin.Number)
			}
			return fmt.Sprintf("rune_gpio_read(%d)", pin.Number), nil
		case "write":
			if !pin.Output {
				return "", diagnostics.New(diagnostics.TargetGPIO, call.Site, "%s GP%d does not support digital output", f.board.ID, pin.Number)
			}
			value, err := f.value(call.Args[1])
			return fmt.Sprintf("rune_gpio_write(%d, %s)", pin.Number, value), err
		}
	}
	return "", diagnostics.New(diagnostics.TargetGPIO, call.Site, "GPIO operation %q is unsupported on %s", call.Func.Name, f.board.ID)
}

func (f *function) pin(expr ir.Expr, site diagnostics.Span) (boards.Pin, error) {
	switch p := concrete(expr).(type) {
	case *ir.IntConst:
		if pin, ok := f.board.Pin(int(p.Value)); ok {
			return pin, nil
		}
		return boards.Pin{}, diagnostics.New(diagnostics.TargetGPIO, site,
			"GP%d is not an available GPIO on %s (use GPIO numbers, not header positions)", p.Value, f.board.ID)
	case *ir.CallNative:
		if p.Func.Package == "gpio" && p.Func.Name == "led" {
			if pin, ok := f.board.LED(); ok {
				return pin, nil
			}
			return boards.Pin{}, diagnostics.New(diagnostics.TargetGPIO, site, "%s has no directly driven onboard GPIO LED", f.board.ID)
		}
	}
	return boards.Pin{}, diagnostics.New(diagnostics.TargetGPIO, site, "pin must be a compile-time GPIO number or gpio.led()")
}

func concrete(expr ir.Expr) ir.Expr {
	if v, ok := expr.(*ir.RequireValue); ok {
		return v.X
	}
	return expr
}
