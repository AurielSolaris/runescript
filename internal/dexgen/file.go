package dexgen

import (
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"hash/adler32"
	"math"
	"slices"
	"strings"
)

const (
	headerSize = 0x70
	intDesc    = "I"
	superClass = "Ljava/lang/Object;"
)

type section struct {
	kind  uint16
	count uint32
	off   uint32
}

type file struct {
	bytes    []byte
	mapItems []section
}

// writeFile lays out one class of static (int...)int methods. Method order is
// name order, since all entries have the same owner and have distinct names.
func writeFile(methods []method) ([]byte, error) {
	// The fixed bound covers all non-instruction data per method, including IDs,
	// encoding overhead, and alignment, with room for the six prototypes.
	bound := uint64(4096 + len(methods)*128)
	for _, m := range methods {
		bound += uint64(len(m.code)) * 2
	}
	if bound > math.MaxUint32 {
		return nil, fmt.Errorf("DEX file exceeds the 32-bit file size limit")
	}

	stringsPool := []string{programClass, superClass}
	used := [maxArgs + 1]bool{}
	for _, m := range methods {
		stringsPool = append(stringsPool, m.name)
		used[m.params] = true
	}
	var prototypes []int
	var protoIndex [maxArgs + 1]uint16
	for n, present := range used {
		if present {
			protoIndex[n] = uint16(len(prototypes))
			prototypes = append(prototypes, n)
			stringsPool = append(stringsPool, shorty(n))
		}
	}
	slices.Sort(stringsPool) // generated pool is exclusively ASCII
	stringIndex := make(map[string]uint32, len(stringsPool))
	for i, s := range stringsPool {
		stringIndex[s] = uint32(i)
	}
	// Descriptor order is also string ID order.
	const (
		intTypeID = iota
		objectTypeID
		programTypeID
	)

	f := file{bytes: make([]byte, headerSize)}
	f.mapItems = append(f.mapItems, section{kind: 0x0000, count: 1})
	stringIDs := f.start(0x0001, len(stringsPool))
	f.bytes = append(f.bytes, make([]byte, len(stringsPool)*4)...)
	typeIDs := f.start(0x0002, 3)
	for _, descriptor := range []string{intDesc, superClass, programClass} {
		f.u32(stringIndex[descriptor])
	}
	protoIDs := f.start(0x0003, len(prototypes))
	for _, n := range prototypes {
		f.u32(stringIndex[shorty(n)], intTypeID, 0) // parameters_off patched below
	}
	methodIDs := f.start(0x0005, len(methods))
	for _, m := range methods {
		f.u16(programTypeID, protoIndex[m.params])
		f.u32(stringIndex[m.name])
	}
	classDefs := f.start(0x0006, 1)
	const noIndex = math.MaxUint32
	const publicFinal = 0x0011
	f.u32(programTypeID, publicFinal, objectTypeID, 0, noIndex, 0, 0, 0)

	dataOff := f.offset()
	var nonempty []int
	for _, n := range prototypes {
		if n > 0 {
			nonempty = append(nonempty, n)
		}
	}
	if len(nonempty) > 0 {
		f.start(0x1001, len(nonempty))
		for _, n := range nonempty {
			f.align()
			f.put32(protoIDs+uint32(protoIndex[n])*12+8, f.offset())
			f.u32(uint32(n))
			for i := 0; i < n; i++ {
				f.u16(intTypeID)
			}
		}
	}

	f.start(0x2002, len(stringsPool))
	for i, s := range stringsPool {
		f.put32(stringIDs+uint32(i)*4, f.offset())
		f.uleb(uint32(len(s)))
		f.bytes = append(f.bytes, s...)
		f.bytes = append(f.bytes, 0)
	}

	f.align()
	f.start(0x2001, len(methods))
	codeOffsets := make([]uint32, len(methods))
	for i, m := range methods {
		f.align()
		codeOffsets[i] = f.offset()
		f.u16(registers, uint16(m.params), uint16(m.outgoing), 0) // zero tries
		f.u32(0, uint32(len(m.code)))                             // absent debug info
		f.u16(m.code...)
	}

	classData := f.start(0x2000, 1)
	f.uleb(0, 0, uint32(len(methods)), 0) // static fields, instance fields, direct methods, virtual methods
	const (
		publicStatic  = 0x0009
		privateStatic = 0x000a
	)
	for i, m := range methods {
		flags := uint32(privateStatic)
		if m.name == "main" {
			flags = publicStatic
		}
		delta := uint32(1)
		if i == 0 {
			delta = 0
		}
		f.uleb(delta, flags, codeOffsets[i])
	}
	f.put32(classDefs+24, classData)

	f.align()
	mapOff := f.start(0x1000, 1)
	f.u32(uint32(len(f.mapItems)))
	for _, s := range f.mapItems {
		f.u16(s.kind, 0)
		f.u32(s.count, s.off)
	}

	copy(f.bytes, "dex\n035\x00")
	f.put32(32, f.offset())
	f.put32(36, headerSize)
	f.put32(40, 0x12345678)
	f.put32(52, mapOff)
	f.put32(56, uint32(len(stringsPool)))
	f.put32(60, stringIDs)
	f.put32(64, 3)
	f.put32(68, typeIDs)
	f.put32(72, uint32(len(prototypes)))
	f.put32(76, protoIDs)
	f.put32(88, uint32(len(methods)))
	f.put32(92, methodIDs)
	f.put32(96, 1)
	f.put32(100, classDefs)
	f.put32(104, f.offset()-dataOff)
	f.put32(108, dataOff)
	// These are the format's integrity fields. Write the digest first because
	// the checksum covers it.
	digest := sha1.Sum(f.bytes[32:])
	copy(f.bytes[12:32], digest[:])
	f.put32(8, adler32.Checksum(f.bytes[12:]))
	return f.bytes, nil
}

func shorty(params int) string {
	return strings.Repeat(intDesc, params+1)
}

func (f *file) start(kind uint16, count int) uint32 {
	off := f.offset()
	f.mapItems = append(f.mapItems, section{kind: kind, count: uint32(count), off: off})
	return off
}

func (f *file) align() {
	for len(f.bytes)%4 != 0 {
		f.bytes = append(f.bytes, 0)
	}
}

func (f *file) offset() uint32 {
	return uint32(len(f.bytes))
}

func (f *file) u16(values ...uint16) {
	for _, v := range values {
		f.bytes = binary.LittleEndian.AppendUint16(f.bytes, v)
	}
}

func (f *file) u32(values ...uint32) {
	for _, v := range values {
		f.bytes = binary.LittleEndian.AppendUint32(f.bytes, v)
	}
}

func (f *file) put32(off, v uint32) {
	binary.LittleEndian.PutUint32(f.bytes[off:], v)
}

func (f *file) uleb(values ...uint32) {
	for _, v := range values {
		for v >= 0x80 {
			f.bytes = append(f.bytes, byte(v)|0x80)
			v >>= 7
		}
		f.bytes = append(f.bytes, byte(v))
	}
}
