package dexgen

import (
	"fmt"
	"math"

	"github.com/AurielSolaris/runescript/internal/ir"
)

const (
	invokeVirtual   = 0x74
	invokeSuper     = 0x75
	invokeInterface = 0x78
	invokeDirect    = 0x76
	invokeStatic    = 0x77
	scratch         = 8
)

type register uint16

type operand struct {
	r    register
	kind byte
}

func ref(r register) operand  { return operand{r, 'L'} }
func word(r register) operand { return operand{r, 'I'} }
func wide(r register) operand { return operand{r, 'J'} }
func kind(desc string) byte {
	switch desc[0] {
	case '[', 'L':
		return 'L'
	case 'D', 'J':
		return 'J'
	default:
		return 'I'
	}
}

type label struct {
	pc    int
	bound bool
	users []int
}
type assembler struct {
	d                *dexFile
	m                *method
	base, next, peak register
	incoming         []int
}

func (a *assembler) init(d *dexFile, m *method, locals int) {
	a.d, a.m = d, m
	if locals > 248 {
		panic(limitError("too many local variables"))
	}
	a.base = scratch + register(locals)
	a.next, a.peak = a.base, a.base
}
func (a *assembler) reset() { a.next = a.base }
func (a *assembler) take(n register) register {
	r := a.next
	if int(r)+int(n) > 256 {
		panic(limitError("expression exceeds the register budget"))
	}
	a.next += n
	a.peak = max(a.peak, a.next)
	return r
}
func (a *assembler) emit(code ...uint16) { a.m.code = append(a.m.code, code...) }
func (a *assembler) pc() int             { return len(a.m.code) }
func (a *assembler) index(sym *symbol, jumbo bool) {
	a.m.fixes = append(a.m.fixes, fixup{a.pc(), sym, jumbo})
	a.emit(0)
	if jumbo {
		a.emit(0)
	}
}
func moveOp(kind byte) uint16 {
	switch kind {
	case 'L':
		return 0x08 // move-object/from16
	case 'J':
		return 0x05 // move-wide/from16
	default:
		return 0x02 // move/from16
	}
}
func (a *assembler) move(dst register, src operand) {
	if dst != src.r {
		a.emit(moveOp(src.kind)|uint16(dst)<<8, uint16(src.r))
	}
}
func (a *assembler) parameter(dst register, k byte) {
	a.emit(moveOp(k)|uint16(dst)<<8, a.m.ins)
	a.incoming = append(a.incoming, a.pc()-1)
	a.m.ins++
	if k == 'J' {
		a.m.ins++
	}
}
func (a *assembler) finish() {
	a.m.regs = uint16(a.peak) + a.m.ins
	for _, i := range a.incoming {
		a.m.code[i] += uint16(a.peak)
	}
}
func (a *assembler) const32(value int32) register {
	r := a.take(1)
	switch {
	case r < 16 && value >= -8 && value <= 7:
		a.emit(0x12 | uint16(r)<<8 | (uint16(value)&15)<<12)
	case value >= math.MinInt16 && value <= math.MaxInt16:
		a.emit(0x13|uint16(r)<<8, uint16(value))
	default:
		a.emit(0x14|uint16(r)<<8, uint16(value), uint16(value>>16))
	}
	return r
}
func (a *assembler) const64(value uint64) register {
	r := a.take(2)
	switch {
	case int64(value) >= math.MinInt16 && int64(value) <= math.MaxInt16:
		a.emit(0x16|uint16(r)<<8, uint16(value))
	case int64(value) >= math.MinInt32 && int64(value) <= math.MaxInt32:
		a.emit(0x17|uint16(r)<<8, uint16(value), uint16(value>>16))
	default:
		a.emit(0x18|uint16(r)<<8, uint16(value), uint16(value>>16), uint16(value>>32), uint16(value>>48))
	}
	return r
}
func (a *assembler) string(value string) register {
	r := a.take(1)
	a.emit(0x1b | uint16(r)<<8) // const-string/jumbo has stable size
	a.index(a.d.str(value), true)
	return r
}
func (a *assembler) cast(r register, t string) register {
	if t != objectDesc {
		a.emit(0x1f | uint16(r)<<8)
		a.index(a.d.typ(t), false)
	}
	return r
}
func (a *assembler) invoke(op uint16, m *methodRef, args ...operand) register {
	var regs [scratch]register
	var words int
	for _, p := range args {
		if words == len(regs) {
			panic(limitError("call exceeds eight argument words"))
		}
		regs[words] = p.r
		words++
		if p.kind == 'J' {
			if words == len(regs) {
				panic(limitError("call exceeds eight argument words"))
			}
			regs[words] = p.r + 1
			words++
		}
	}
	a.m.outs = max(a.m.outs, uint16(words))
	compact, adjacent := words <= 5, true
	for i, r := range regs[:words] {
		compact = compact && r < 16
		adjacent = adjacent && r == regs[0]+register(i)
	}
	switch {
	case compact:
		// 35c takes up to five four-bit registers directly, including
		// both register words of each wide value.
		a.emit(op - 6 | uint16(words)<<12 | uint16(regs[4])<<8)
		a.index(&m.symbol, false)
		a.emit(uint16(regs[0]) | uint16(regs[1])<<4 | uint16(regs[2])<<8 | uint16(regs[3])<<12)
	case adjacent:
		a.emit(op | uint16(words)<<8)
		a.index(&m.symbol, false)
		a.emit(uint16(regs[0]))
	default:
		var dst register
		for _, p := range args {
			a.move(dst, p)
			dst++
			if p.kind == 'J' {
				dst++
			}
		}
		a.emit(op | uint16(words)<<8)
		a.index(&m.symbol, false)
		a.emit(0)
	}
	switch m.proto.result {
	case "V":
		return 0
	default:
		k := kind(m.proto.result)
		width, op := register(1), uint16(0x0a)
		if k == 'L' {
			op = 0x0c
		}
		if k == 'J' {
			op = 0x0b
			width = 2
		}
		r := a.take(width)
		a.emit(op | uint16(r)<<8)
		return r
	}
}
func (a *assembler) call(op uint16, owner, name, result string, params []string, args ...operand) register {
	return a.invoke(op, a.d.method(owner, name, result, params...), args...)
}
func (a *assembler) new(t string) register {
	r := a.take(1)
	a.emit(0x22 | uint16(r)<<8)
	a.index(a.d.typ(t), false)
	return r
}
func (a *assembler) array(t string, size register) register {
	r := a.take(1)
	a.move(7, word(size))
	a.emit(0x7023)
	a.index(a.d.typ(t), false)
	a.move(r, ref(0))
	return r
}
func (a *assembler) arrayGet(array, index register, t string) register {
	r := a.take(1)
	a.emit(0x46|uint16(r)<<8, uint16(array)|uint16(index)<<8)
	return a.cast(r, t)
}
func (a *assembler) arrayPut(array, index, value register) {
	a.emit(0x4d|uint16(value)<<8, uint16(array)|uint16(index)<<8)
}
func (a *assembler) mark(l *label) {
	if l.bound {
		panic("DEX label defined twice")
	}
	l.pc, l.bound = a.pc(), true
	for _, pc := range l.users {
		a.patch(pc, l.pc)
	}
	l.users = nil
}
func (a *assembler) jump(l *label) {
	pc := a.pc()
	a.emit(0x2a, 0, 0)
	if l.bound {
		a.patch(pc, l.pc)
	} else {
		l.users = append(l.users, pc)
	}
}
func (a *assembler) patch(pc, to int) {
	offset := int64(to) - int64(pc)
	if offset == 0 || offset < math.MinInt32 || offset > math.MaxInt32 {
		panic(limitError("unrepresentable DEX branch span"))
	}
	a.m.code[pc+1] = uint16(offset)
	a.m.code[pc+2] = uint16(offset >> 16)
}
func (a *assembler) ifZero(op uint16, r register, l *label) {
	a.emit((op^1)|uint16(r)<<8, 5)
	a.jump(l)
}
func (a *assembler) ifPair(op uint16, x, y operand, l *label) {
	a.move(6, x)
	a.move(7, y)
	a.emit((op^1)|6<<8|7<<12, 5)
	a.jump(l)
}
func (a *assembler) ret(desc string, r register) {
	op := uint16(0x0f)
	switch {
	case desc == "V":
		op = 0x0e
		r = 0
	case kind(desc) == 'L':
		op = 0x11
	case kind(desc) == 'J':
		op = 0x10
	}
	a.emit(op | uint16(r)<<8)
}
func (a *assembler) throw(r register) { a.emit(0x27 | uint16(r)<<8) }
func (a *assembler) staticGet(f *fieldRef) register {
	r := a.take(1)
	a.emit(0x62 | uint16(r)<<8)
	a.index(&f.symbol, false)
	return r
}
func (a *assembler) staticSet(f *fieldRef, r register) {
	a.emit(0x69 | uint16(r)<<8)
	a.index(&f.symbol, false)
}
func (a *assembler) pos(site ir.Span) {
	if site.Start.Line <= 0 || site.Start.File == nil {
		return
	}
	name := site.Start.File.Name
	last := len(a.m.debug) - 1
	p := position{a.pc(), site.Start.Line, name}
	if last >= 0 && a.m.debug[last].pc == p.pc {
		a.m.debug[last] = p
		return
	}
	if last >= 0 && a.m.debug[last].line == p.line && a.m.debug[last].file == p.file {
		return
	}
	a.m.debug = append(a.m.debug, p)
}

type limitError string
type targetError struct{ err error }

func unsupported(site ir.Span, format string, args ...any) {
	panic(targetError{targetDiagnostic(site, fmt.Sprintf(format, args...))})
}
