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

type Board struct {
	ID, Name, CPU, Triple, Backend   string
	SRAMStart, SRAMBytes, StackBytes uint32
	LogicMillivolts                  int
	FiveVoltTolerant                 bool
	pins                             map[int]Pin
	led                              int
}

var registry = map[string]Board{
	"pico": {
		ID: "pico", Name: "Raspberry Pi Pico (RP2040)", CPU: "cortex-m0+",
		Triple: "arm-none-eabi", Backend: "rp2040",
		SRAMStart: 0x20000000, SRAMBytes: 264 * 1024, StackBytes: 8 * 1024,
		LogicMillivolts: 3300, pins: picoPins(), led: 25,
	},
}

func picoPins() map[int]Pin {
	pins := make(map[int]Pin)
	// GP23, GP24 and GP29 are used by board circuitry. GP25 is
	// connected to the onboard LED and exposed here only as an output.
	for _, gp := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 26, 27, 28} {
		pins[gp] = Pin{Number: gp, Input: true, Output: true, PullUp: true, PullDown: true}
	}
	pins[25] = Pin{Number: 25, Output: true}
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
	return nil
}
