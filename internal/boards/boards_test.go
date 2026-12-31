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
	if _, ok := Lookup("pico2-w"); ok {
		t.Fatal("Pico 2 W must not resolve to a supported non-wireless profile")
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

func TestAdditionalPicoProfiles(t *testing.T) {
	for _, tc := range []struct {
		id, cpu, backend string
		bytes            uint32
		led, pullDown    bool
	}{
		{"pico-w", "cortex-m0+", "rp2040", 264 * 1024, false, true},
		{"pico2", "cortex-m33", "rp2350", 520 * 1024, true, false},
	} {
		t.Run(tc.id, func(t *testing.T) {
			p, ok := Lookup(tc.id)
			if !ok || p.CPU != tc.cpu || p.Backend != tc.backend || p.SRAMBytes != tc.bytes {
				t.Fatalf("incorrect target profile: %+v", p)
			}
			if err := p.Validate(); err != nil {
				t.Fatal(err)
			}
			led, hasLED := p.LED()
			if hasLED != tc.led || hasLED && (led.Number != 25 || !led.Output || led.Input) {
				t.Fatalf("incorrect LED mapping: %+v, supported=%t", led, hasLED)
			}
			pin, ok := p.Pin(0)
			if !ok || !pin.Input || !pin.Output || !pin.PullUp || pin.PullDown != tc.pullDown {
				t.Fatalf("incorrect header GPIO: %+v", pin)
			}
			for _, gp := range []int{23, 24, 29, 36, 40} {
				if _, ok := p.Pin(gp); ok {
					t.Fatalf("reserved GP%d exposed", gp)
				}
			}
			if p.Serial != (SerialPins{UARTTX: 0, UARTRX: 1, SPIRX: 16, SPICS: 17, SPISCK: 18, SPITX: 19, I2CSDA: 4, I2CSCL: 5}) {
				t.Fatalf("incorrect peripheral pins: %+v", p.Serial)
			}
		})
	}
}
