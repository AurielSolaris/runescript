package dexgen

import (
	"github.com/AurielSolaris/runescript/internal/archiveio"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
	"github.com/AurielSolaris/runescript/stdlib"
)

const (
	byteArray    = "[B"
	byteOutput   = "Ljava/io/ByteArrayOutputStream;"
	byteInput    = "Ljava/io/ByteArrayInputStream;"
	outputStream = "Ljava/io/OutputStream;"
	inputStream  = "Ljava/io/InputStream;"
	zipOutput    = "Ljava/util/zip/ZipOutputStream;"
	zipInput     = "Ljava/util/zip/ZipInputStream;"
	zipEntry     = "Ljava/util/zip/ZipEntry;"
	gzipOutput   = "Ljava/util/zip/GZIPOutputStream;"
	gzipInput    = "Ljava/util/zip/GZIPInputStream;"
	hashSet      = "Ljava/util/HashSet;"
)

func (c *compiler) archiveCall(n *ir.CallNative) register {
	args := make([]operand, len(n.Args))
	for i, arg := range n.Args {
		args[i] = ref(c.val(arg))
	}
	c.pos(n.Site)
	// The qualifier participates in catchable error messages.
	return c.invoke(invokeStatic, c.b.archiveMethod(n.Func.Name, n.Pkg), args...)
}
func (b *program) archiveMethod(name, qualifier string) *methodRef {
	if b.archiveMethods == nil {
		b.archiveMethods = map[string]*methodRef{}
	}
	key := qualifier + "." + name
	if m := b.archiveMethods[key]; m != nil {
		return m
	}
	result := listDesc
	params := []string{listDesc}
	switch name {
	case "entry":
		result = objectArray
		params = []string{stringDesc, listDesc}
	case "name":
		result = stringDesc
		params = []string{objectArray}
	case "bytes":
		params = []string{objectArray}
	}
	c := b.androidMethod(b.class, "archive$"+qualifier+"$"+name, result, 0x000a, false, params...)
	b.archiveMethods[key] = c.m.ref
	begin := c.pc()
	var out register
	switch name {
	case "entry":
		c.archiveName(8, key)
		c.archiveLimit(c.listSize(9), archiveio.MaxBytes, key)
		out = c.archiveEntry(8, c.copyList(9))
	case "name":
		out = c.archiveNameAt(8)
	case "bytes":
		out = c.copyList(c.archiveDataAt(8))
	case "zip":
		out = c.packZip(8, key)
	case "unzip":
		out = c.unpackZip(8, key)
	case "gzip", "gunzip":
		out = c.gzip(8, key, name == "gzip")
	case "tar":
		out = c.packTar(8, key)
	case "untar":
		out = c.unpackTar(8, key)
	}
	end := c.pc()
	c.ret(result, out)
	if name != "entry" && name != "name" && name != "bytes" {
		h := c.pc()
		errorReg := c.take(1)
		c.emit(0x0d | uint16(errorReg)<<8)
		detail := c.call(invokeVirtual, "Ljava/lang/Throwable;", "getMessage", stringDesc, nil, ref(errorReg))
		detail = c.call(invokeStatic, stringDesc, "valueOf", stringDesc, []string{objectDesc}, ref(detail))
		c.throw(c.newError(types.ArgumentErrorT, c.concat(c.string(key+": "), detail), c.boxInt(c.const32(4))))
		c.protect(begin, end, []catchLabel{{"Ljava/io/IOException;", &label{pc: h, bound: true}}, {"Ljava/lang/IllegalArgumentException;", &label{pc: h, bound: true}}})
		c.finishRegions()
	}
	c.finish()
	return c.m.ref
}
func (c *compiler) archiveFail(op, why string) { c.fault(types.ArgumentErrorT, 4, op+": "+why) }

func (c *compiler) archiveLimit(size register, limit int, op string) {
	good := &label{}
	base := c.next
	c.ifPair(0x37, word(size), word(c.const32(int32(limit))), good)
	c.archiveFail(op, "archive limit exceeded")
	c.mark(good)
	c.next = base
}
func (c *compiler) archiveName(name register, op string) {
	part := "[^/:\\\\\x00]+"
	ok, bad := &label{}, &label{}
	base := c.next
	matches := func(pattern string) register {
		return c.call(invokeVirtual, stringDesc, "matches", "Z", []string{stringDesc}, ref(name), ref(c.string(pattern)))
	}
	c.ifZero(0x38, matches("(?:"+part+"/)*"+part), bad)
	c.ifZero(0x38, matches("(?s)(?:.*/)?[.]{1,2}(?:/.*)?"), ok)
	c.mark(bad)
	c.archiveFail(op, "unsafe archive entry name")
	c.mark(ok)
	c.next = base
}
func (c *compiler) archiveUnique(names, name register, op string) {
	ok := &label{}
	c.ifZero(0x39, c.call(invokeVirtual, hashSet, "add", "Z", []string{objectDesc}, ref(names), ref(name)), ok)
	base := c.next
	c.archiveFail(op, "duplicate archive entry")
	c.mark(ok)
	c.next = base
}
func (c *compiler) archiveEntry(name, data register) register {
	entry := c.array(objectArray, c.const32(2))
	c.arrayPut(entry, c.const32(0), name)
	c.arrayPut(entry, c.const32(1), data)
	return entry
}
func (c *compiler) archiveNameAt(entry register) register {
	return c.arrayGet(entry, c.const32(0), stringDesc)
}
func (c *compiler) archiveDataAt(entry register) register {
	return c.arrayGet(entry, c.const32(1), listDesc)
}
func (c *compiler) copyList(input register) register {
	r := c.new(listDesc)
	c.call(invokeDirect, listDesc, "<init>", "V", []string{"Ljava/util/Collection;"}, ref(r), ref(input))
	return r
}
func (c *compiler) plainObject(typ string) register {
	r := c.new(typ)
	c.call(invokeDirect, typ, "<init>", "V", nil, ref(r))
	return r
}
func (c *compiler) rawBytes(list register, op string) register {
	n := c.listSize(list)
	c.archiveLimit(n, archiveio.MaxBytes, op)
	out := c.array(byteArray, n)
	i := c.const32(0)
	loop, done := &label{}, &label{}
	c.mark(loop)
	c.ifPair(0x35, word(i), word(n), done)
	v := c.listGet(list, i, types.Uint8)
	c.nonnull(v)
	b := c.intValue(v)
	c.emit(0x4f|uint16(b)<<8, uint16(out)|uint16(i)<<8)
	c.increment(i)
	c.jump(loop)
	c.mark(done)
	return out
}
func (c *compiler) boxedBytes(raw register, op string) register {
	n := c.byteLen(raw)
	c.archiveLimit(n, archiveio.MaxBytes, op)
	out := c.new(listDesc)
	c.call(invokeDirect, listDesc, "<init>", "V", []string{"I"}, ref(out), word(n))
	i := c.const32(0)
	loop, done := &label{}, &label{}
	c.mark(loop)
	c.ifPair(0x35, word(i), word(n), done)
	c.listAdd(out, c.boxInt(c.byteAt(raw, i)))
	c.increment(i)
	c.jump(loop)
	c.mark(done)
	return out
}
func (c *compiler) streamInput(list register, op string) register {
	input := c.new(byteInput)
	c.call(invokeDirect, byteInput, "<init>", "V", []string{byteArray}, ref(input), ref(c.rawBytes(list, op)))
	return input
}
func (c *compiler) streamBytes(in, total register, op string) register {
	return c.readStream(in, total, func() { c.archiveLimit(total, archiveio.MaxBytes, op) })
}

func (c *compiler) readStream(in, total register, checkLimit func()) register {
	out := c.plainObject(byteOutput)
	buffer := c.array(byteArray, c.const32(4096))
	loop, done := &label{}, &label{}
	c.mark(loop)
	read := c.call(invokeVirtual, inputStream, "read", "I", []string{byteArray}, ref(in), ref(buffer))
	c.ifZero(0x3a, read, done)
	c.move(total, word(c.intBinary(0x90, total, read)))
	checkLimit()
	c.call(invokeVirtual, outputStream, "write", "V", []string{byteArray, "I", "I"}, ref(out), ref(buffer), word(c.const32(0)), word(read))
	c.jump(loop)
	c.mark(done)
	return c.outputBytes(out)
}
func (c *compiler) outputBytes(out register) register {
	return c.call(invokeVirtual, byteOutput, "toByteArray", byteArray, nil, ref(out))
}
func (c *compiler) streamWrite(out, raw register) {
	c.call(invokeVirtual, outputStream, "write", "V", []string{byteArray}, ref(out), ref(raw))
}
func (c *compiler) gzip(input register, op string, compress bool) register {
	if compress {
		out := c.plainObject(byteOutput)
		z := c.new(gzipOutput)
		c.call(invokeDirect, gzipOutput, "<init>", "V", []string{outputStream}, ref(z), ref(out))
		c.streamWrite(z, c.rawBytes(input, op))
		c.call(invokeVirtual, outputStream, "close", "V", nil, ref(z))
		return c.boxedBytes(c.outputBytes(out), op)
	}
	z := c.new(gzipInput)
	c.call(invokeDirect, gzipInput, "<init>", "V", []string{inputStream}, ref(z), ref(c.streamInput(input, op)))
	raw := c.streamBytes(z, c.const32(0), op)
	c.call(invokeVirtual, inputStream, "close", "V", nil, ref(z))
	return c.boxedBytes(raw, op)
}

func (c *compiler) packZip(entries register, op string) register {
	n := c.listSize(entries)
	c.archiveLimit(n, archiveio.MaxEntries, op)
	// Android 6's ZipOutputStream rejects zero entries. Emit the standard
	// empty end-of-central-directory record for this case.
	nonempty := &label{}
	c.ifZero(0x39, n, nonempty)
	empty := c.array(byteArray, c.const32(22))
	for i, ch := range []int32{'P', 'K', 5, 6} {
		c.putByte(empty, c.const32(int32(i)), c.const32(ch))
	}
	c.ret(listDesc, c.boxedBytes(empty, op))
	c.mark(nonempty)
	out, z := c.plainObject(byteOutput), c.new(zipOutput)
	names := c.plainObject(hashSet)
	c.call(invokeDirect, zipOutput, "<init>", "V", []string{outputStream}, ref(z), ref(out))
	i, total := c.const32(0), c.const32(0)
	loop, done := &label{}, &label{}
	c.mark(loop)
	c.ifPair(0x35, word(i), word(n), done)
	e := c.listGet(entries, i, stdlib.ArchiveEntry)
	c.nonnull(e)
	name, data := c.archiveNameAt(e), c.archiveDataAt(e)
	c.archiveUnique(names, name, op)
	c.move(total, word(c.intBinary(0x90, total, c.listSize(data))))
	c.archiveLimit(total, archiveio.MaxBytes, op)
	entry := c.new(zipEntry)
	c.call(invokeDirect, zipEntry, "<init>", "V", []string{stringDesc}, ref(entry), ref(name))
	c.call(invokeVirtual, zipEntry, "setTime", "V", []string{"J"}, ref(entry), wide(c.const64(315532800000)))
	c.call(invokeVirtual, zipOutput, "putNextEntry", "V", []string{zipEntry}, ref(z), ref(entry))
	c.streamWrite(z, c.rawBytes(data, op))
	c.call(invokeVirtual, zipOutput, "closeEntry", "V", nil, ref(z))
	c.archiveLimit(c.call(invokeVirtual, byteOutput, "size", "I", nil, ref(out)), archiveio.MaxBytes, op)
	c.increment(i)
	c.jump(loop)
	c.mark(done)
	c.call(invokeVirtual, outputStream, "close", "V", nil, ref(z))
	return c.boxedBytes(c.outputBytes(out), op)
}
func (c *compiler) unpackZip(list register, op string) register {
	raw := c.rawBytes(list, op)
	size := c.byteLen(raw)
	bad, lengthOK, valid := &label{}, &label{}, &label{}
	c.ifPair(0x35, word(size), word(c.const32(22)), lengthOK)
	c.jump(bad)
	c.mark(lengthOK)
	// Locate the ZIP end-of-central-directory record, including its
	// optional comment. This also rejects streams truncated after a local
	// file and prevents arbitrary non-ZIP bytes reading as an empty ZIP.
	i := c.intBinary(0x91, size, c.const32(22))
	minimum := c.intBinary(0x91, size, c.const32(65557))
	head, next := &label{}, &label{}
	c.mark(head)
	c.ifZero(0x3a, i, bad)
	c.ifPair(0x34, word(i), word(minimum), bad)
	for j, ch := range []int32{'P', 'K', 5, 6} {
		x := c.byteAt(raw, c.intBinary(0x90, i, c.const32(int32(j))))
		c.ifPair(0x33, word(x), word(c.const32(ch)), next)
	}
	comment := c.intBinary(0x90, c.byteAt(raw, c.intBinary(0x90, i, c.const32(20))),
		c.intBinary(0x98, c.byteAt(raw, c.intBinary(0x90, i, c.const32(21))), c.const32(8)))
	c.ifPair(0x32, word(c.intBinary(0x90, c.intBinary(0x90, i, c.const32(22)), comment)), word(size), valid)
	c.mark(next)
	c.emit(0xd8|uint16(i)<<8, uint16(i)|0xff00)
	c.jump(head)
	c.mark(bad)
	c.archiveFail(op, "invalid ZIP directory")
	c.mark(valid)
	entries := c.intBinary(0x90, c.byteAt(raw, c.intBinary(0x90, i, c.const32(10))),
		c.intBinary(0x98, c.byteAt(raw, c.intBinary(0x90, i, c.const32(11))), c.const32(8)))
	c.archiveLimit(entries, archiveio.MaxEntries, op)

	source := c.new(byteInput)
	c.call(invokeDirect, byteInput, "<init>", "V", []string{byteArray}, ref(source), ref(raw))
	z := c.new(zipInput)
	c.call(invokeDirect, zipInput, "<init>", "V", []string{inputStream}, ref(z), ref(source))
	out, names, total := c.plainObject(listDesc), c.plainObject(hashSet), c.const32(0)
	loop, done := &label{}, &label{}
	c.mark(loop)
	entry := c.call(invokeVirtual, zipInput, "getNextEntry", zipEntry, nil, ref(z))
	c.ifZero(0x38, entry, done)
	c.archiveLimit(c.listSize(out), archiveio.MaxEntries-1, op)
	name := c.call(invokeVirtual, zipEntry, "getName", stringDesc, nil, ref(entry))
	c.archiveName(name, op)
	c.archiveUnique(names, name, op)
	c.listAdd(out, c.archiveEntry(name, c.boxedBytes(c.streamBytes(z, total, op), op)))
	c.call(invokeVirtual, zipInput, "closeEntry", "V", nil, ref(z))
	c.jump(loop)
	c.mark(done)
	c.call(invokeVirtual, inputStream, "close", "V", nil, ref(z))
	ok := &label{}
	c.ifPair(0x32, word(c.listSize(out)), word(entries), ok)
	c.archiveFail(op, "ZIP directory entry count mismatch")
	c.mark(ok)
	return out
}
