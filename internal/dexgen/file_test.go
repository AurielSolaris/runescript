package dexgen

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
)

func TestIdentifierPoolLimit(t *testing.T) {
	d := newDEX()
	for i := range 65537 {
		d.method(programClass, fmt.Sprintf("m%05d", i), "I")
	}
	if _, err := d.write(); err == nil || !strings.Contains(err.Error(), "identifier pool limit") {
		t.Fatalf("overfull method pool returned %v", err)
	}
}

func TestJumboStringFixup(t *testing.T) {
	d := newDEX()
	class := d.addClass(programClass, objectDesc)
	m := &method{ref: d.method(programClass, "main", "Ljava/lang/String;"), flags: 0x0009}
	class.methods = append(class.methods, m)
	for i := range 65536 {
		d.str(fmt.Sprintf("padding%05d", i))
	}
	a := assembler{}
	a.init(d, m, 0)
	a.ret(stringDesc, a.string("z"))
	a.finish()
	image, err := d.write()
	if err != nil {
		t.Fatal(err)
	}
	if id := d.strings["z"].index; id < 65536 {
		t.Fatalf("test string index %d did not require a jumbo operand", id)
	}
	u16 := binary.LittleEndian.Uint16
	u32 := binary.LittleEndian.Uint32
	mapOff := u32(image[52:])
	for count, at := u32(image[mapOff:]), mapOff+4; count != 0; count, at = count-1, at+12 {
		if u16(image[at:]) != 0x2001 {
			continue
		}
		code := u32(image[at+8:]) + 16
		if op, actual := u16(image[code:])&0xff, u32(image[code+2:]); op != 0x1b || actual != d.strings["z"].index {
			t.Fatalf("opcode %#x, string index %d, want jumbo index %d", op, actual, d.strings["z"].index)
		}
		return
	}
	t.Fatal("DEX map has no code items")
}
