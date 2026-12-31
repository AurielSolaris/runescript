package boards

import (
	"slices"
	"testing"
)

func TestPicoProfile(t *testing.T) {
	b, ok := Lookup("pico")
	if !ok || !slices.Contains(IDs(), "pico") {
		t.Fatal("Pico missing from board registry")
	}
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
	if b.CPU != "cortex-m0+" || b.Triple != "arm-none-eabi" ||
		b.SRAMStart != 0x20000000 || b.SRAMBytes != 264*1024 ||
		b.LogicMillivolts != 3300 || b.FiveVoltTolerant {
		t.Fatalf("unexpected target profile: %+v", b)
	}
	led, ok := b.LED()
	if !ok || led.Number != 25 || !led.Supports(Output) || led.Supports(Input) ||
		led.Supports(PullUp) || led.Supports(PullDown) {
		t.Fatalf("unexpected LED pin: %+v", led)
	}
	for _, gp := range []int{0, 22, 26, 28} {
		p, ok := b.Pin(gp)
		if !ok || !p.Supports(Input) || !p.Supports(Output) || !p.Supports(PullUp) || !p.Supports(PullDown) || p.Supports(Mode(9)) {
			t.Errorf("unexpected pin capabilities for GP%d: %+v", gp, p)
		}
	}
	for _, gp := range []int{-1, 23, 24, 29, 30, 36, 38, 40} {
		if _, ok := b.Pin(gp); ok {
			t.Errorf("unavailable GPIO index %d accepted", gp)
		}
	}
	if _, ok := Lookup("pico-w"); ok {
		t.Fatal("Pico W has a different LED circuit and must not resolve to Pico")
	}
}

func TestInvalidConfiguration(t *testing.T) {
	valid, _ := Lookup("pico")
	for _, mutate := range []func(*Board){
		func(b *Board) { b.Triple = "" },
		func(b *Board) { b.SRAMStart++ },
		func(b *Board) { b.StackBytes = b.SRAMBytes },
		func(b *Board) { b.StackBytes++ },
		func(b *Board) { b.SRAMStart = 0xffff0000 },
		func(b *Board) { b.LogicMillivolts = 0 },
	} {
		b := valid
		mutate(&b)
		if err := b.Validate(); err == nil {
			t.Errorf("invalid profile accepted: %+v", b)
		}
	}
}
