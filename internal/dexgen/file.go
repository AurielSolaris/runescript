package dexgen

import (
	"cmp"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"hash/adler32"
	"math"
	"slices"
	"strings"
	"unicode/utf16"
)

const (
	headerSize   = 0x70
	objectDesc   = "Ljava/lang/Object;"
	programClass = "Lrunescript/generated/Program;"
	noIndex      = math.MaxUint32
)

type symbol struct{ index uint32 }
type prototype struct {
	symbol
	result string
	params []string
	shorty string
}
type methodRef struct {
	symbol
	owner, name string
	proto       *prototype
}
type fieldRef struct {
	symbol
	owner, name, typ string
}
type class struct {
	name, super string
	interfaces  []string
	fields      []*field
	methods     []*method
}
type field struct {
	ref   *fieldRef
	flags uint32
}
type method struct {
	ref             *methodRef
	flags           uint32
	virtual         bool
	regs, ins, outs uint16
	code            []uint16
	fixes           []fixup
	tries           []tryRegion
	debug           []position
}
type fixup struct {
	pc     int
	target *symbol
	jumbo  bool
}
type handler struct {
	typ string
	pc  int
}
type tryRegion struct {
	start, end int
	handlers   []handler
}
type position struct {
	pc, line int
	file     string
}
type dexFile struct {
	strings map[string]*symbol
	types   map[string]*symbol
	protos  map[string]*prototype
	methods map[string]*methodRef
	fields  map[string]*fieldRef
	classes []*class
}

func newDEX() *dexFile {
	return &dexFile{
		strings: map[string]*symbol{}, types: map[string]*symbol{}, protos: map[string]*prototype{},
		methods: map[string]*methodRef{}, fields: map[string]*fieldRef{},
	}
}
func intern(pool map[string]*symbol, name string) *symbol {
	if old := pool[name]; old != nil {
		return old
	}
	s := &symbol{}
	pool[name] = s
	return s
}
func (d *dexFile) str(value string) *symbol { return intern(d.strings, value) }
func (d *dexFile) typ(desc string) *symbol {
	d.str(desc)
	return intern(d.types, desc)
}
func (d *dexFile) addClass(name, super string) *class {
	d.typ(name)
	d.typ(super)
	c := &class{name: name, super: super}
	d.classes = append(d.classes, c)
	return c
}
func (d *dexFile) method(owner, name, result string, params ...string) *methodRef {
	pkey := strings.Join(params, "") + "#" + result
	p := d.protos[pkey]
	if p == nil {
		shorty := func(t string) byte {
			if t[0] == '[' {
				return 'L'
			}
			return t[0]
		}
		s := []byte{shorty(result)}
		d.typ(result)
		for _, a := range params {
			d.typ(a)
			s = append(s, shorty(a))
		}
		d.str(string(s))
		p = &prototype{result: result, params: params, shorty: string(s)}
		d.protos[pkey] = p
	}
	key := owner + "#" + name + "#" + pkey
	m := d.methods[key]
	if m == nil {
		d.typ(owner)
		d.str(name)
		m = &methodRef{owner: owner, name: name, proto: p}
		d.methods[key] = m
	}
	return m
}
func (d *dexFile) field(owner, name, typ string) *fieldRef {
	key := owner + "#" + name + "#" + typ
	if f := d.fields[key]; f != nil {
		return f
	}
	d.typ(owner)
	d.typ(typ)
	d.str(name)
	f := &fieldRef{owner: owner, name: name, typ: typ}
	d.fields[key] = f
	return f
}

type section struct {
	kind       uint16
	count, off uint32
}
type file struct {
	bytes    []byte
	mapItems []section
}

func (d *dexFile) registerMetadata() {
	for _, c := range d.classes {
		for _, iface := range c.interfaces {
			d.typ(iface)
		}
		for _, m := range c.methods {
			for _, p := range m.debug {
				if p.file != "" {
					d.str(p.file)
				}
			}
			for _, tr := range m.tries {
				for _, h := range tr.handlers {
					d.typ(h.typ)
				}
			}
		}
	}
}

func (d *dexFile) fits(limit int) bool {
	return len(d.types) <= min(65535, limit) && len(d.protos) <= min(65535, limit) &&
		len(d.methods) <= limit && len(d.fields) <= limit
}

func (d *dexFile) write() ([]byte, error) {
	d.registerMetadata()

	if !d.fits(65536) {
		return nil, fmt.Errorf("DEX identifier pool limit exceeded")
	}
	stringNames := make([]string, 0, len(d.strings))
	for s := range d.strings {
		stringNames = append(stringNames, s)
	}
	units := map[string][]uint16{}
	for _, s := range stringNames {
		units[s] = utf16.Encode([]rune(s))
	}
	slices.SortFunc(stringNames, func(a, b string) int { return slices.Compare(units[a], units[b]) })
	for i, s := range stringNames {
		d.strings[s].index = uint32(i)
	}
	types := make([]string, 0, len(d.types))
	for s := range d.types {
		types = append(types, s)
	}
	si := func(s string) uint32 { return d.strings[s].index }
	ti := func(s string) uint32 { return d.types[s].index }
	slices.SortFunc(types, func(a, b string) int { return cmp.Compare(si(a), si(b)) })
	for i, s := range types {
		d.types[s].index = uint32(i)
	}

	protos := make([]*prototype, 0, len(d.protos))
	for _, p := range d.protos {
		protos = append(protos, p)
	}
	slices.SortFunc(protos, func(a, b *prototype) int {
		if n := cmp.Compare(ti(a.result), ti(b.result)); n != 0 {
			return n
		}
		return slices.CompareFunc(a.params, b.params, func(x, y string) int { return cmp.Compare(ti(x), ti(y)) })
	})
	for i, p := range protos {
		p.index = uint32(i)
	}
	fields := make([]*fieldRef, 0, len(d.fields))
	for _, f := range d.fields {
		fields = append(fields, f)
	}
	slices.SortFunc(fields, func(a, b *fieldRef) int {
		if n := cmp.Compare(ti(a.owner), ti(b.owner)); n != 0 {
			return n
		}
		if n := cmp.Compare(si(a.name), si(b.name)); n != 0 {
			return n
		}
		return cmp.Compare(ti(a.typ), ti(b.typ))
	})
	for i, f := range fields {
		f.index = uint32(i)
	}
	methods := make([]*methodRef, 0, len(d.methods))
	for _, m := range d.methods {
		methods = append(methods, m)
	}
	slices.SortFunc(methods, func(a, b *methodRef) int {
		if n := cmp.Compare(ti(a.owner), ti(b.owner)); n != 0 {
			return n
		}
		if n := cmp.Compare(si(a.name), si(b.name)); n != 0 {
			return n
		}
		return cmp.Compare(a.proto.index, b.proto.index)
	})
	for i, m := range methods {
		m.index = uint32(i)
	}

	f := file{bytes: make([]byte, headerSize)}
	f.mapItems = append(f.mapItems, section{kind: 0, count: 1})
	stringIDs := f.reserve(1, len(stringNames), 4)
	typeIDs := f.start(2, len(types))
	for _, s := range types {
		f.u32(si(s))
	}
	protoIDs := f.start(3, len(protos))
	for _, p := range protos {
		f.u32(si(p.shorty), ti(p.result), 0)
	}
	fieldIDs := f.start(4, len(fields))
	for _, a := range fields {
		f.u16(uint16(ti(a.owner)), uint16(ti(a.typ)))
		f.u32(si(a.name))
	}
	methodIDs := f.start(5, len(methods))
	for _, m := range methods {
		f.u16(uint16(ti(m.owner)), uint16(m.proto.index))
		f.u32(si(m.name))
	}
	classDefs := f.start(6, len(d.classes))
	for _, c := range d.classes {
		f.u32(ti(c.name), 0x0001, ti(c.super), 0, noIndex, 0, 0, 0)
	}
	dataOff := f.offset()
	var lists []*prototype
	for _, p := range protos {
		if len(p.params) != 0 {
			lists = append(lists, p)
		}
	}
	count := len(lists)
	for _, class := range d.classes {
		if len(class.interfaces) != 0 {
			count++
		}
	}
	f.start(0x1001, count)
	for _, p := range lists {
		f.align()
		f.put32(protoIDs+p.index*12+8, f.offset())
		f.u32(uint32(len(p.params)))
		for _, t := range p.params {
			f.u16(uint16(ti(t)))
		}
	}
	for i, c := range d.classes {
		if len(c.interfaces) == 0 {
			continue
		}
		f.align()
		f.put32(classDefs+uint32(i)*32+12, f.offset())
		f.u32(uint32(len(c.interfaces)))
		for _, iface := range c.interfaces {
			f.u16(uint16(ti(iface)))
		}
	}
	f.start(0x2002, len(stringNames))
	for i, s := range stringNames {
		f.put32(stringIDs+uint32(i)*4, f.offset())
		f.text(units[s])
	}

	var definitions []*method
	for _, c := range d.classes {
		for _, m := range c.methods {
			if m.flags&nativeAccess == 0 {
				definitions = append(definitions, m)
			}
		}
	}
	debugOffsets := map[*method]uint32{}
	var debugCount int
	for _, m := range definitions {
		if len(m.debug) != 0 {
			debugCount++
		}
	}
	f.start(0x2003, debugCount)
	for _, m := range definitions {
		if len(m.debug) == 0 {
			continue
		}
		debugOffsets[m] = f.offset()
		line, pc, source := m.debug[0].line, 0, ""
		f.uleb(uint32(line), uint32(len(m.ref.proto.params)))
		for range m.ref.proto.params {
			f.uleb(0)
		}
		for _, p := range m.debug {
			if p.pc != pc {
				f.bytes = append(f.bytes, 1)
				f.uleb(uint32(p.pc - pc))
				pc = p.pc
			}
			if p.line != line {
				f.bytes = append(f.bytes, 2)
				f.sleb(int32(p.line - line))
				line = p.line
			}
			if p.file != source {
				f.bytes = append(f.bytes, 9)
				if p.file == "" {
					f.uleb(0)
				} else {
					f.uleb(si(p.file) + 1)
				}
				source = p.file
			}
			f.bytes = append(f.bytes, 14) // special opcode, address +0, line +0
		}
		f.bytes = append(f.bytes, 0)
	}

	f.align()
	f.start(0x2001, len(definitions))
	codeOffsets := map[*method]uint32{}
	for _, m := range definitions {
		f.align()
		codeOffsets[m] = f.offset()
		if err := f.writeCode(m, debugOffsets[m], ti); err != nil {
			return nil, fmt.Errorf("%s: %w", m.ref.name, err)
		}
	}
	f.start(0x2000, len(d.classes))
	for i, c := range d.classes {
		f.put32(classDefs+uint32(i)*32+24, f.offset())
		var static, instance []*field
		for _, field := range c.fields {
			if field.flags&8 != 0 {
				static = append(static, field)
			} else {
				instance = append(instance, field)
			}
		}
		var direct, virtual []*method
		for _, m := range c.methods {
			if m.virtual {
				virtual = append(virtual, m)
			} else {
				direct = append(direct, m)
			}
		}
		f.uleb(uint32(len(static)), uint32(len(instance)), uint32(len(direct)), uint32(len(virtual)))
		for _, list := range [][]*field{static, instance} {
			slices.SortFunc(list, func(a, b *field) int { return cmp.Compare(a.ref.index, b.ref.index) })
			var previous uint32
			for _, field := range list {
				f.uleb(field.ref.index-previous, field.flags)
				previous = field.ref.index
			}
		}
		for _, list := range [][]*method{direct, virtual} {
			slices.SortFunc(list, func(a, b *method) int { return cmp.Compare(a.ref.index, b.ref.index) })
			var previous uint32
			for _, m := range list {
				f.uleb(m.ref.index-previous, m.flags, codeOffsets[m])
				previous = m.ref.index
			}
		}
	}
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
	f.put32(56, uint32(len(stringNames)))
	f.put32(60, stringIDs)
	f.put32(64, uint32(len(types)))
	f.put32(68, typeIDs)
	f.put32(72, uint32(len(protos)))
	f.put32(76, protoIDs)
	f.put32(80, uint32(len(fields)))
	f.put32(84, fieldIDs)
	f.put32(88, uint32(len(methods)))
	f.put32(92, methodIDs)
	f.put32(96, uint32(len(d.classes)))
	f.put32(100, classDefs)
	f.put32(104, f.offset()-dataOff)
	f.put32(108, dataOff)
	digest := sha1.Sum(f.bytes[32:])
	copy(f.bytes[12:32], digest[:])
	f.put32(8, adler32.Checksum(f.bytes[12:]))
	return f.bytes, nil
}

func (f *file) writeCode(m *method, debug uint32, ti func(string) uint32) error {
	if len(m.tries) > math.MaxUint16 {
		return fmt.Errorf("too many protected regions")
	}
	for _, fix := range m.fixes {
		m.code[fix.pc] = uint16(fix.target.index)
		if fix.jumbo {
			m.code[fix.pc+1] = uint16(fix.target.index >> 16)
		}
	}
	f.u16(m.regs, m.ins, m.outs, uint16(len(m.tries)))
	f.u32(debug, uint32(len(m.code)))
	f.u16(m.code...)
	if len(m.tries) == 0 {
		return nil
	}
	if len(m.code)%2 != 0 {
		f.u16(0)
	}
	var catches file
	catches.uleb(uint32(len(m.tries)))
	for _, tr := range m.tries {
		if tr.end-tr.start > math.MaxUint16 || catches.offset() > math.MaxUint16 {
			return fmt.Errorf("protected region or handler exceeds DEX encoding limit")
		}
		f.u32(uint32(tr.start))
		f.u16(uint16(tr.end-tr.start), uint16(catches.offset()))
		catches.sleb(int32(len(tr.handlers)))
		for _, h := range tr.handlers {
			catches.uleb(ti(h.typ), uint32(h.pc))
		}
	}
	f.bytes = append(f.bytes, catches.bytes...)
	return nil
}
func (f *file) text(chars []uint16) {
	f.uleb(uint32(len(chars)))
	for _, r := range chars {
		switch {
		case r != 0 && r < 0x80:
			f.bytes = append(f.bytes, byte(r))
		case r < 0x800:
			f.bytes = append(f.bytes, 0xc0|byte(r>>6), 0x80|byte(r&63))
		default:
			f.bytes = append(f.bytes, 0xe0|byte(r>>12), 0x80|byte(r>>6&63), 0x80|byte(r&63))
		}
	}
	f.bytes = append(f.bytes, 0)
}
func (f *file) reserve(kind uint16, count, width int) uint32 {
	off := f.start(kind, count)
	f.bytes = append(f.bytes, make([]byte, count*width)...)
	return off
}
func (f *file) start(kind uint16, count int) uint32 {
	if count == 0 {
		return 0
	}
	off := f.offset()
	f.mapItems = append(f.mapItems, section{kind: kind, count: uint32(count), off: off})
	return off
}
func (f *file) align() {
	for len(f.bytes)%4 != 0 {
		f.bytes = append(f.bytes, 0)
	}
}
func (f *file) offset() uint32      { return uint32(len(f.bytes)) }
func (f *file) put32(off, v uint32) { binary.LittleEndian.PutUint32(f.bytes[off:], v) }
func (f *file) u16(vs ...uint16) {
	for _, v := range vs {
		f.bytes = binary.LittleEndian.AppendUint16(f.bytes, v)
	}
}
func (f *file) u32(vs ...uint32) {
	for _, v := range vs {
		f.bytes = binary.LittleEndian.AppendUint32(f.bytes, v)
	}
}
func (f *file) uleb(vs ...uint32) {
	for _, v := range vs {
		for v >= 0x80 {
			f.bytes = append(f.bytes, byte(v)|0x80)
			v >>= 7
		}
		f.bytes = append(f.bytes, byte(v))
	}
}
func (f *file) sleb(v int32) {
	for {
		b := byte(v) & 0x7f
		v >>= 7
		if (v == 0 && b&0x40 == 0) || (v == -1 && b&0x40 != 0) {
			f.bytes = append(f.bytes, b)
			return
		}
		f.bytes = append(f.bytes, b|0x80)
	}
}
