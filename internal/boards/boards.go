// Package boards describes hardware profiles independently of code generation.
package boards

import (
	"fmt"
	"sort"
)

type Pin struct {
	Number                          int
	Input, Output, PullUp, PullDown bool
}

type Mode int

const (
	Input Mode = iota
	Output
	PullUp
	PullDown
)

func (p Pin) Supports(mode Mode) bool {
	switch mode {
	case Input:
		return p.Input
	case Output:
		return p.Output
	case PullUp:
		return p.Input && p.PullUp
	case PullDown:
		return p.Input && p.PullDown
	default:
		return false
	}
}

// SerialPins specifies the board wiring used by the initial hardware controllers.
type SerialPins struct {
	UARTTX, UARTRX              int
	SPIRX, SPICS, SPISCK, SPITX int
	I2CSDA, I2CSCL              int
}

type Board struct {
	ID, Name, CPU, Triple, Backend   string
	SRAMStart, SRAMBytes, StackBytes uint32
	LogicMillivolts                  int
	FiveVoltTolerant                 bool
	Serial                           SerialPins
	pins                             map[int]Pin
	led                              int
}

var picoSerial = SerialPins{
	UARTTX: 0, UARTRX: 1,
	SPIRX: 16, SPICS: 17, SPISCK: 18, SPITX: 19,
	I2CSDA: 4, I2CSCL: 5,
}

var registry = map[string]Board{
	"pico": {
		ID: "pico", Name: "Raspberry Pi Pico (RP2040)", CPU: "cortex-m0+",
		Triple: "arm-none-eabi", Backend: "rp2040",
		SRAMStart: 0x20000000, SRAMBytes: 264 * 1024, StackBytes: 8 * 1024,
		LogicMillivolts: 3300, Serial: picoSerial, pins: picoPins(25, true), led: 25,
	},
	"pico-w": {
		ID: "pico-w", Name: "Raspberry Pi Pico W (RP2040)", CPU: "cortex-m0+",
		Triple: "arm-none-eabi", Backend: "rp2040",
		SRAMStart: 0x20000000, SRAMBytes: 264 * 1024, StackBytes: 8 * 1024,
		LogicMillivolts: 3300, Serial: picoSerial, pins: picoPins(-1, true), led: -1,
	},
	"pico2": {
		ID: "pico2", Name: "Raspberry Pi Pico 2 (RP2350A)", CPU: "cortex-m33",
		Triple: "arm-none-eabi", Backend: "rp2350",
		SRAMStart: 0x20000000, SRAMBytes: 520 * 1024, StackBytes: 8 * 1024,
		LogicMillivolts: 3300, Serial: picoSerial, pins: picoPins(25, false), led: 25,
	},
}

func picoPins(led int, pullDown bool) map[int]Pin {
	pins := make(map[int]Pin)
	// Other GP numbers are routed to onboard circuitry. The Pico W
	// also uses GP25 for its wireless chip instead of a direct LED.
	for gp := 0; gp <= 28; gp++ {
		if gp <= 22 || gp >= 26 {
			pins[gp] = Pin{Number: gp, Input: true, Output: true, PullUp: true, PullDown: pullDown}
		}
	}
	if led >= 0 {
		pins[led] = Pin{Number: led, Output: true}
	}
	return pins
}

func Lookup(id string) (Board, bool) {
	board, ok := registry[id]
	return board, ok
}

func IDs() []string {
	ids := make([]string, 0, len(registry))
	for id := range registry {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (b Board) Pin(number int) (Pin, bool) {
	pin, ok := b.pins[number]
	return pin, ok
}

func (b Board) LED() (Pin, bool) { return b.Pin(b.led) }

func (b Board) Validate() error {
	end := uint64(b.SRAMStart) + uint64(b.SRAMBytes)
	if b.ID == "" || b.CPU == "" || b.Triple == "" || b.Backend == "" ||
		b.StackBytes == 0 || b.StackBytes >= b.SRAMBytes || end > 0xffffffff ||
		b.SRAMStart%256 != 0 || b.StackBytes%8 != 0 || end%8 != 0 || b.LogicMillivolts <= 0 {
		return fmt.Errorf("invalid target configuration for board %q", b.ID)
	}
	serial := b.Serial
	used := map[int]bool{}
	for _, gp := range []int{serial.UARTTX, serial.UARTRX, serial.SPIRX, serial.SPICS, serial.SPISCK, serial.SPITX, serial.I2CSDA, serial.I2CSCL} {
		pin, ok := b.Pin(gp)
		if !ok || !pin.Input || !pin.Output || used[gp] {
			return fmt.Errorf("invalid or duplicate peripheral pin GP%d on board %q", gp, b.ID)
		}
		used[gp] = true
	}
	return nil
}
