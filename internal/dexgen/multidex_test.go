package dexgen

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestAPKExceedsSingleDEXMethodLimit(t *testing.T) {
	const count = 65537
	makeProgram := func() (*dexFile, *class) {
		d := newDEX()
		entry := d.addClass(programClass, objectDesc)
		for i := range count {
			name := fmt.Sprintf("rune$%05d", i)
			m := &method{ref: d.method(programClass, name, "V"), flags: 0x000a}
			a := assembler{}
			a.init(d, m, 0)
			a.ret("V", 0)
			a.finish()
			entry.methods = append(entry.methods, m)
		}
		return d, entry
	}
	d, entry := makeProgram()
	images, err := d.writeAPK(entry, 0)
	if err != nil || len(images) < 2 {
		t.Fatalf("writeAPK produced %d images: %v", len(images), err)
	}
	seen := make(map[string]bool, count)
	for i, image := range images {
		u32 := func(offset uint32) uint32 { return binary.LittleEndian.Uint32(image[offset:]) }
		if methods := u32(88); methods > 65536 {
			t.Fatalf("image %d has %d method IDs", i+1, methods)
		}
		// With no calls this fixture has only method IDs for definitions.
		for j := range u32(88) {
			nameIndex := u32(u32(92) + j*8 + 4)
			stringOffset := u32(u32(60) + nameIndex*4)
			text := image[stringOffset+1:] // These short ASCII names have a one-byte ULEB length.
			name := string(text[:bytes.IndexByte(text, 0)])
			if seen[name] {
				t.Fatalf("duplicate method %s", name)
			}
			seen[name] = true
		}
	}
	for i := range count {
		if name := fmt.Sprintf("rune$%05d", i); !seen[name] {
			t.Fatalf("missing method %s", name)
		}
	}
	d, entry = makeProgram()
	again, err := d.writeAPK(entry, 0)
	if err != nil || len(again) != len(images) {
		t.Fatalf("second build produced %d images: %v", len(again), err)
	}
	for i := range images {
		if !bytes.Equal(again[i], images[i]) {
			t.Fatalf("image %d varies between builds", i+1)
		}
	}
}

func TestAPKPoolBudgetPreservesFallbackDiagnostic(t *testing.T) {
	d := newDEX()
	entry := d.addClass(programClass, objectDesc)
	if _, err := d.writeAPK(entry, 1); err == nil {
		t.Fatal("accepted a budget smaller than the root class and its superclass")
	}
}
