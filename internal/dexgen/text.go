package dexgen

import (
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (c *compiler) concat(x, y register) register {
	return c.call(invokeVirtual, stringDesc, "concat", stringDesc, []string{stringDesc}, ref(x), ref(y))
}
func (c *compiler) concatParts(parts ...register) register {
	result := parts[0]
	for _, p := range parts[1:] {
		result = c.concat(result, p)
	}
	return result
}
func (c *compiler) objectString(x register) register {
	return c.call(invokeVirtual, objectDesc, "toString", stringDesc, nil, ref(x))
}
func (c *compiler) stringEquals(x, y register) register {
	return c.call(invokeVirtual, stringDesc, "equals", "Z", []string{objectDesc}, ref(x), ref(y))
}
func (c *compiler) valueString(r register, t *types.Type) register {
	out := c.take(1)
	present, done := &label{}, &label{}
	c.ifZero(0x39, r, present)
	c.move(out, ref(c.string("null")))
	c.jump(done)
	c.mark(present)
	var text register
	switch t.Kind {
	case types.String:
		text = r
	case types.Signed, types.Unsigned, types.Bool:
		text = c.objectString(r)
	case types.Char:
		text = c.call(invokeStatic, "Ljava/lang/Character;", "toChars", "[C", []string{"I"}, word(c.intValue(r)))
		s := c.new(stringDesc)
		c.call(invokeDirect, stringDesc, "<init>", "V", []string{"[C"}, ref(s), ref(text))
		text = s
	case types.Error:
		class := c.call(invokeVirtual, objectDesc, "getClass", "Ljava/lang/Class;", nil, ref(r))
		name := c.call(invokeVirtual, "Ljava/lang/Class;", "getSimpleName", stringDesc, nil, ref(class))
		msg := c.call(invokeVirtual, runeError, "getMessage", stringDesc, nil, ref(r))
		empty := c.call(invokeVirtual, stringDesc, "isEmpty", "Z", nil, ref(msg))
		c.move(out, ref(name))
		c.ifZero(0x39, empty, done)
		text = c.concatParts(name, c.string(": "), msg)
	case types.Class:
		end := c.take(1)
		c.move(7, ref(r))
		c.emit(0x7021)
		c.emit(0xd8|uint16(end)<<8, 0xff00)
		text = c.concatParts(c.string("[object "), c.arrayGet(r, end, stringDesc), c.string("]"))
	case types.Struct:
		text = c.string(t.Name + "{")
		for i, field := range t.Fields {
			if i != 0 {
				text = c.concat(text, c.string(", "))
			}
			v := c.arrayGet(r, c.const32(int32(i)), desc(field.Type))
			text = c.concat(text, c.string(field.Name+": "))
			switch field.Type.Kind {
			case types.String:
				data := c.take(1)
				blank, done := &label{}, &label{}
				c.ifZero(0x38, v, blank)
				c.move(data, ref(v))
				c.jump(done)
				c.mark(blank)
				c.move(data, ref(c.string("")))
				c.mark(done)
				text = c.concatParts(text, c.string("\""), data, c.string("\""))
			case types.Char:
				text = c.concatParts(text, c.string("'"), c.valueString(v, field.Type), c.string("'"))
			default:
				text = c.concat(text, c.valueString(v, field.Type))
			}
		}
		text = c.concat(text, c.string("}"))
	case types.Float:
		text = c.invoke(invokeStatic, c.b.floatFormatter(t.Bits), ref(r))
	default:
		unsupported(c.site, "text formatting of %s", t)
	}
	c.move(out, ref(text))
	c.mark(done)
	return out
}

func (c *compiler) trace(n *ir.Trace) {
	const stream = "Ljava/io/PrintStream;"
	out := c.staticGet(c.d.field("Ljava/lang/System;", "out", stream))
	line := c.string("")
	for i, e := range n.Args {
		value := c.valueString(c.val(e), e.Type())
		if i != 0 {
			line = c.concat(line, c.string(" "))
		}
		line = c.concat(line, value)
	}
	c.call(invokeVirtual, stream, "println", "V", []string{stringDesc}, ref(out), ref(line))
}
func (c *compiler) utf8(s register) register {
	return c.call(invokeVirtual, stringDesc, "getBytes", "[B", []string{stringDesc}, ref(s), ref(c.string("UTF-8")))
}
func (c *compiler) byteLen(bytes register) register {
	r := c.take(1)
	c.move(7, ref(bytes))
	c.emit(0x7021)
	c.move(r, word(0))
	return r
}
func (c *compiler) native(n *ir.CallNative) register {
	if n.Func.Package == "rune:android" {
		return c.androidCall(n)
	}
	if n.Func.Package == "rune:jni" {
		return c.jniCall(n)
	}
	if n.Func.Package == "rune:room" {
		return c.roomCall(n)
	}
	if n.Func.Package == "rune:archive" {
		return c.archiveCall(n)
	}
	if n.Func.Package == "http" {
		return c.androidHTTPCall(n)
	}
	if n.Func.Package == "fs" && n.Func.Name == "exists" && c.b.android != nil {
		path := c.val(n.Args[0])
		c.pos(n.Site)
		return c.invoke(invokeStatic, c.b.androidFSExists(), ref(path))
	}
	if n.Func.Package != "string" {
		unsupported(n.Site, "standard library function %s.%s", n.Func.Package, n.Func.Name)
	}
	args := make([]register, len(n.Args))
	for i, a := range n.Args {
		args[i] = c.val(a)
	}
	c.pos(n.Site)
	a := args[0]
	switch n.Func.Name {
	case "clone":
		return a
	case "len":
		return c.boxInt(c.byteLen(c.utf8(a)))
	case "runeCount":
		size := c.call(invokeVirtual, stringDesc, "length", "I", nil, ref(a))
		return c.boxInt(c.call(invokeVirtual, stringDesc, "codePointCount", "I", []string{"I", "I"}, ref(a), word(c.const32(0)), word(size)))
	case "contains", "hasPrefix", "hasSuffix":
		name := map[string]string{"contains": "contains", "hasPrefix": "startsWith", "hasSuffix": "endsWith"}[n.Func.Name]
		param := stringDesc
		if name == "contains" {
			param = "Ljava/lang/CharSequence;"
		}
		return c.boxBool(c.call(invokeVirtual, stringDesc, name, "Z", []string{param}, ref(a), ref(args[1])))
	case "index", "lastIndex", "indexRune":
		name, argType, b, k := "indexOf", stringDesc, args[1], byte('L')
		if n.Func.Name == "lastIndex" {
			name = "lastIndexOf"
		}
		if n.Func.Name == "indexRune" {
			argType, b, k = "I", c.intValue(b), 'I'
		}
		i := c.call(invokeVirtual, stringDesc, name, "I", []string{argType}, ref(a), operand{b, k})
		notFound := &label{}
		c.ifZero(0x3a, i, notFound)
		c.move(i, word(c.byteLen(c.utf8(c.call(invokeVirtual, stringDesc, "substring", stringDesc,
			[]string{"I", "I"}, ref(a), word(c.const32(0)), word(i))))))
		c.mark(notFound)
		return c.boxInt(i)
	case "compare":
		return c.boxInt(c.compareBytes(c.utf8(a), c.utf8(args[1])))
	case "trimSpace":
		// Use the same Unicode White_Space set as Go's strings.TrimSpace.
		const space = `[\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]`
		pattern := c.string(`\A` + space + `+|(?<!` + space + `)` + space + `+\z`)
		return c.call(invokeVirtual, stringDesc, "replaceAll", stringDesc, []string{stringDesc, stringDesc},
			ref(a), ref(pattern), ref(c.string("")))
	case "slice":
		return c.stringSlice(a, args[1], args[2])
	case "bytes":
		data := c.utf8(a)
		size := c.byteLen(data)
		out := c.new(listDesc)
		c.call(invokeDirect, listDesc, "<init>", "V", []string{"I"}, ref(out), word(size))
		i := c.const32(0)
		head, done := &label{}, &label{}
		c.mark(head)
		c.ifPair(0x35, word(i), word(size), done)
		c.listAdd(out, c.boxInt(c.byteAt(data, i)))
		c.emit(0xd8|uint16(i)<<8, uint16(i)|0x0100)
		c.jump(head)
		c.mark(done)
		return out
	}
	unsupported(n.Site, "standard library function %s.%s", n.Func.Package, n.Func.Name)
	return 0
}
func (c *compiler) byteAt(buf, i register) register {
	r := c.take(1)
	c.emit(0x48|uint16(r)<<8, uint16(buf)|uint16(i)<<8) // aget-byte
	mask := c.const32(255)
	c.emit(0x95|uint16(r)<<8, uint16(r)|uint16(mask)<<8)
	return r
}
func (c *compiler) compareBytes(a, b register) register {
	an, bn := c.byteLen(a), c.byteLen(b)
	i, result := c.const32(0), c.take(1)
	head, shorter, less, more, done := &label{}, &label{}, &label{}, &label{}, &label{}
	c.mark(head)
	c.ifPair(0x35, word(i), word(an), shorter)
	c.ifPair(0x35, word(i), word(bn), more)
	x, y := c.byteAt(a, i), c.byteAt(b, i)
	c.ifPair(0x34, word(x), word(y), less)
	c.ifPair(0x36, word(x), word(y), more)
	c.emit(0xd8|uint16(i)<<8, uint16(i)|0x0100)
	c.jump(head)
	c.mark(shorter)
	c.ifPair(0x34, word(an), word(bn), less)
	c.move(result, word(c.const32(0)))
	c.jump(done)
	c.mark(less)
	c.move(result, word(c.const32(-1)))
	c.jump(done)
	c.mark(more)
	c.move(result, word(c.const32(1)))
	c.mark(done)
	return result
}
func (c *compiler) stringSlice(s, lo, hi register) register {
	bytes := c.utf8(s)
	length, a, b := c.byteLen(bytes), c.intValue(lo), c.intValue(hi)
	bad, good := &label{}, &label{}
	c.ifZero(0x3a, a, bad)
	c.ifPair(0x36, word(b), word(length), bad)
	c.ifPair(0x37, word(a), word(b), good)
	c.mark(bad)
	msg := c.concatParts(c.string("bounds ["), c.objectString(lo), c.string(":"), c.objectString(hi),
		c.string("] are out of range for a string of "), c.objectString(c.boxInt(length)), c.string(" bytes"))
	c.throw(c.newError(types.RangeErrorT, msg, c.boxInt(c.const32(4))))
	c.mark(good)
	for _, idx := range []register{a, b} {
		ok := &label{}
		c.ifPair(0x32, word(idx), word(length), ok)
		value := c.byteAt(bytes, idx)
		c.ifPair(0x34, word(value), word(c.const32(128)), ok)
		c.ifPair(0x35, word(value), word(c.const32(192)), ok)
		msg := c.concatParts(c.string("byte offset "), c.objectString(c.boxInt(idx)), c.string(" is inside a character"))
		c.throw(c.newError(types.RangeErrorT, msg, c.boxInt(c.const32(4))))
		c.mark(ok)
	}
	n := c.take(1)
	c.emit(0x91|uint16(n)<<8, uint16(b)|uint16(a)<<8)
	out := c.new(stringDesc)
	c.call(invokeDirect, stringDesc, "<init>", "V", []string{"[B", "I", "I", stringDesc},
		ref(out), ref(bytes), word(a), word(n), ref(c.string("UTF-8")))
	return out
}
