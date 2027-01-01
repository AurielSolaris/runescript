package dexgen

import (
	"github.com/AurielSolaris/runescript/internal/archiveio"
	"github.com/AurielSolaris/runescript/stdlib"
)

const arraysDesc = "Ljava/util/Arrays;"

func (c *compiler) byteCopy(from, start, to, at, size register) {
	c.call(invokeStatic, "Ljava/lang/System;", "arraycopy", "V", []string{objectDesc, "I", objectDesc, "I", "I"},
		ref(from), word(start), ref(to), word(at), word(size))
}
func (c *compiler) newText(raw, start, length register, charset string) register {
	out := c.new(stringDesc)
	c.call(invokeDirect, stringDesc, "<init>", "V", []string{byteArray, "I", "I", stringDesc},
		ref(out), ref(raw), word(start), word(length), ref(c.string(charset)))
	return out
}
func (c *compiler) putByte(raw, i, v register) {
	c.emit(0x4f|uint16(v)<<8, uint16(raw)|uint16(i)<<8)
}
func (c *compiler) putText(raw register, offset int32, text string) {
	value := c.utf8(c.string(text))
	c.byteCopy(value, c.const32(0), raw, c.const32(offset), c.const32(int32(len(text))))
}
func (c *compiler) octalWrite(raw, value register, at, width int32) {
	n := c.call(invokeStatic, "Ljava/lang/Integer;", "toOctalString", stringDesc, []string{"I"}, word(value))
	padded := c.concat(c.string("00000000000"), n)
	data := c.utf8(padded)
	end := c.byteLen(data)
	c.byteCopy(data, c.intBinary(0x91, end, c.const32(width)), raw, c.const32(at), c.const32(width))
}
func (c *compiler) octalRead(raw, start register, width int32) register {
	v := c.newText(raw, start, c.const32(width), "US-ASCII")
	v = c.call(invokeVirtual, stringDesc, "trim", stringDesc, nil, ref(v))
	return c.call(invokeStatic, "Ljava/lang/Integer;", "parseInt", "I", []string{stringDesc, "I"}, ref(v), word(c.const32(8)))
}
func (c *compiler) tarChecksum(raw, start register) register {
	refMethod := c.d.method(programClass, "archive$tarChecksum", "I", byteArray, "I")
	if c.b.archiveMethods["$tarChecksum"] == nil {
		c.b.archiveMethods["$tarChecksum"] = refMethod
		m := &method{ref: refMethod, flags: 0x000a}
		c.b.class.methods = append(c.b.class.methods, m)
		g := compiler{b: c.b}
		g.init(c.d, m, 2)
		g.parameter(8, 'L')
		g.parameter(9, 'I')
		i, sum, limit := g.const32(0), g.const32(0), g.const32(512)
		loop, read, advance, done := &label{}, &label{}, &label{}, &label{}
		g.mark(loop)
		g.ifPair(0x35, word(i), word(limit), done)
		g.ifPair(0x34, word(i), word(g.const32(148)), read)
		g.ifPair(0x35, word(i), word(g.const32(156)), read)
		g.emit(0xd8|uint16(sum)<<8, uint16(sum)|32<<8)
		g.jump(advance)
		g.mark(read)
		x := g.byteAt(8, g.intBinary(0x90, 9, i))
		g.emit(0x90|uint16(sum)<<8, uint16(sum)|uint16(x)<<8)
		g.mark(advance)
		g.increment(i)
		g.jump(loop)
		g.mark(done)
		g.ret("I", sum)
		g.finish()
	}
	return c.invoke(invokeStatic, refMethod, ref(raw), word(start))
}
func (c *compiler) tarPadding(size register) register {
	v := c.intBinary(0x91, c.const32(0), size)
	return c.intBinary(0x95, v, c.const32(511))
}
func (c *compiler) archiveTarName(name register, op string) {
	ok := &label{}
	base := c.next
	value := c.call(invokeVirtual, stringDesc, "matches", "Z", []string{stringDesc}, ref(name), ref(c.string("[ -~]{1,100}")))
	c.ifZero(0x39, value, ok)
	c.archiveFail(op, "USTAR entry names require 1–100 printable ASCII bytes")
	c.mark(ok)
	c.next = base
}

func (c *compiler) packTar(entries register, op string) register {
	n := c.listSize(entries)
	c.archiveLimit(n, archiveio.MaxEntries, op)
	output, names, i := c.plainObject(byteOutput), c.plainObject(hashSet), c.const32(0)
	loop, done := &label{}, &label{}
	c.mark(loop)
	c.ifPair(0x35, word(i), word(n), done)
	entry := c.listGet(entries, i, stdlib.ArchiveEntry)
	c.nonnull(entry)
	name := c.archiveNameAt(entry)
	c.archiveTarName(name, op)
	c.archiveUnique(names, name, op)
	nameBytes := c.utf8(name)
	nameSize := c.byteLen(nameBytes)
	c.archiveLimit(nameSize, 100, op)
	raw := c.rawBytes(c.archiveDataAt(entry), op)
	size := c.byteLen(raw)
	pad := c.tarPadding(size)
	expected := c.intBinary(0x90, c.call(invokeVirtual, byteOutput, "size", "I", nil, ref(output)), size)
	expected = c.intBinary(0x90, expected, c.intBinary(0x90, pad, c.const32(1536)))
	c.archiveLimit(expected, archiveio.MaxBytes, op)

	h := c.array(byteArray, c.const32(512))
	c.byteCopy(nameBytes, c.const32(0), h, c.const32(0), nameSize)
	c.putText(h, 100, "0000644")
	c.putText(h, 108, "0000000")
	c.putText(h, 116, "0000000")
	c.octalWrite(h, size, 124, 11)
	c.putText(h, 136, "00000000000")
	c.putText(h, 156, "0")
	c.putText(h, 257, "ustar\x0000")
	c.octalWrite(h, c.tarChecksum(h, c.const32(0)), 148, 6)
	c.putByte(h, c.const32(155), c.const32(32))
	c.streamWrite(output, h)
	c.streamWrite(output, raw)
	c.streamWrite(output, c.array(byteArray, pad))
	c.increment(i)
	c.jump(loop)
	c.mark(done)
	c.streamWrite(output, c.array(byteArray, c.const32(1024)))
	return c.boxedBytes(c.outputBytes(output), op)
}
func (c *compiler) unpackTar(data register, op string) register {
	raw := c.rawBytes(data, op)
	size := c.byteLen(raw)
	out, names, i := c.plainObject(listDesc), c.plainObject(hashSet), c.const32(0)
	loop, bad, done, check := &label{}, &label{}, &label{}, &label{}
	c.mark(loop)
	left := c.intBinary(0x91, size, i)
	c.ifPair(0x34, word(left), word(c.const32(512)), bad)
	c.ifZero(0x39, c.byteAt(raw, i), check)
	c.ifPair(0x34, word(left), word(c.const32(1024)), bad)
	tail := c.call(invokeStatic, arraysDesc, "copyOfRange", byteArray, []string{byteArray, "I", "I"},
		ref(raw), word(i), word(c.intBinary(0x90, i, c.const32(1024))))
	zero := c.array(byteArray, c.const32(1024))
	c.ifZero(0x39, c.call(invokeStatic, arraysDesc, "equals", "Z", []string{byteArray, byteArray}, ref(tail), ref(zero)), done)
	c.jump(bad)
	c.mark(check)
	c.archiveLimit(c.listSize(out), archiveio.MaxEntries-1, op)
	magic := c.newText(raw, c.intBinary(0x90, i, c.const32(257)), c.const32(6), "US-ASCII")
	c.ifZero(0x38, c.stringEquals(magic, c.string("ustar\x00")), bad)
	kind := c.byteAt(raw, c.intBinary(0x90, i, c.const32(156)))
	reg := &label{}
	c.ifZero(0x38, kind, reg)
	c.ifPair(0x33, word(kind), word(c.const32('0')), bad)
	c.mark(reg)
	// The portable writer emits short names without a USTAR prefix.
	c.ifZero(0x39, c.byteAt(raw, c.intBinary(0x90, i, c.const32(345))), bad)
	expected := c.octalRead(raw, c.intBinary(0x90, i, c.const32(148)), 8)
	c.ifPair(0x33, word(expected), word(c.tarChecksum(raw, i)), bad)
	name := c.newText(raw, i, c.const32(100), "UTF-8")
	end := c.call(invokeVirtual, stringDesc, "indexOf", "I", []string{"I"}, ref(name), word(c.const32(0)))
	full := &label{}
	c.ifZero(0x3a, end, full)
	c.move(name, ref(c.call(invokeVirtual, stringDesc, "substring", stringDesc, []string{"I", "I"}, ref(name), word(c.const32(0)), word(end))))
	c.mark(full)
	c.archiveName(name, op)
	c.archiveTarName(name, op)
	c.archiveUnique(names, name, op)
	length := c.octalRead(raw, c.intBinary(0x90, i, c.const32(124)), 12)
	c.ifZero(0x3a, length, bad)
	c.archiveLimit(length, archiveio.MaxBytes, op)
	begin := c.intBinary(0x90, i, c.const32(512))
	payloadEnd := c.intBinary(0x90, begin, length)
	next := c.intBinary(0x90, payloadEnd, c.tarPadding(length))
	c.ifPair(0x36, word(next), word(size), bad)
	part := c.call(invokeStatic, arraysDesc, "copyOfRange", byteArray, []string{byteArray, "I", "I"}, ref(raw), word(begin), word(payloadEnd))
	c.listAdd(out, c.archiveEntry(name, c.boxedBytes(part, op)))
	c.move(i, word(next))
	c.jump(loop)
	c.mark(bad)
	c.archiveFail(op, "invalid or unsupported USTAR entry")
	c.mark(done)
	return out
}
