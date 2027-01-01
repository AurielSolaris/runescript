package dexgen

const decimalDesc = "Ljava/math/BigDecimal;"

func (b *program) floatFormatter(bits int) *methodRef {
	single := bits == 32
	name := "formatDouble"
	if single {
		name = "formatFloat"
	}
	refMethod := b.d.method(programClass, name, stringDesc, floatDesc)
	if b.floatFormats == nil {
		b.floatFormats = map[*methodRef]bool{}
	}
	if b.floatFormats[refMethod] {
		return refMethod
	}
	b.floatFormats[refMethod] = true
	m := &method{ref: refMethod, flags: 0x000a}
	b.class.methods = append(b.class.methods, m)
	c := compiler{b: b}
	c.init(b.d, m, 1)
	c.parameter(8, 'L')
	c.emitFloatFormatter(8, single)
	c.finish()
	return refMethod
}

func (c *compiler) decimalInt(name string, r register) register {
	return c.call(invokeVirtual, decimalDesc, name, "I", nil, ref(r))
}
func (c *compiler) decimalPair(name, result string, a, b register) register {
	return c.call(invokeVirtual, decimalDesc, name, result, []string{decimalDesc}, ref(a), ref(b))
}
func (c *compiler) intBinary(op uint16, x, y register) register {
	out := c.take(1)
	c.emit(op|uint16(out)<<8, uint16(x)|uint16(y)<<8)
	return out
}
func (c *compiler) doubleCompare(x, y register) register {
	r := c.take(1)
	c.emit(0x2f|uint16(r)<<8, uint16(x)|uint16(y)<<8)
	return r
}

func (c *compiler) emitFloatFormatter(input register, single bool) {
	d := c.floatValue(input)
	finite, nonzero := &label{}, &label{}
	nonfinite := &label{}
	c.ifZero(0x39, c.call(invokeStatic, floatDesc, "isNaN", "Z", []string{"D"}, wide(d)), nonfinite)
	c.ifZero(0x38, c.call(invokeStatic, floatDesc, "isInfinite", "Z", []string{"D"}, wide(d)), finite)
	c.mark(nonfinite)
	c.ret(stringDesc, c.objectString(input))
	c.mark(finite)
	sign := c.doubleCompare(d, c.const64(0))
	c.ifZero(0x39, sign, nonzero)
	c.ret(stringDesc, c.string("0"))
	c.mark(nonzero)
	magnitude := c.call(invokeStatic, "Ljava/lang/Math;", "abs", "D", []string{"D"}, wide(d))
	exact := c.new(decimalDesc)
	c.call(invokeDirect, decimalDesc, "<init>", "V", []string{"D"}, ref(exact), wide(magnitude))
	exponent := c.intBinary(0x91, c.decimalInt("precision", exact), c.decimalInt("scale", exact))
	precision := c.const32(1)
	limit := int32(17)
	if single {
		limit = 9
	}
	maxDigits, one, halfEven := c.const32(limit), c.const32(1), c.const32(6)
	best, closest := c.take(1), c.take(1)
	loop, chosen := &label{}, &label{}
	c.mark(loop)
	scale := c.intBinary(0x91, precision, exponent)
	c.move(best, ref(c.const32(0)))
	c.move(closest, ref(c.const32(0)))
	unitBase := c.call(invokeStatic, decimalDesc, "valueOf", decimalDesc, []string{"J"}, wide(c.const64(1)))
	unit := c.call(invokeVirtual, decimalDesc, "scaleByPowerOfTen", decimalDesc, []string{"I"},
		ref(unitBase), word(c.intBinary(0x91, c.const32(0), scale)))
	rounded := c.call(invokeVirtual, decimalDesc, "setScale", decimalDesc, []string{"I", "I"},
		ref(exact), word(scale), word(halfEven))
	base := c.next
	for _, neighbor := range []string{"subtract", "", "add"} {
		c.next = base
		candidate := rounded
		if neighbor != "" {
			candidate = c.decimalPair(neighbor, decimalDesc, rounded, unit)
		}
		skip, replace, tie := &label{}, &label{}, &label{}
		c.ifZero(0x3d, c.decimalInt("signum", candidate), skip)
		roundtrip := c.call(invokeVirtual, decimalDesc, "doubleValue", "D", nil, ref(candidate))
		if single {
			c.move(4, wide(roundtrip))
			c.emit(0x408c, 0x0089)
			c.move(roundtrip, wide(0))
		}
		c.ifZero(0x39, c.doubleCompare(roundtrip, magnitude), skip)
		delta := c.decimalPair("subtract", decimalDesc, candidate, exact)
		delta = c.call(invokeVirtual, decimalDesc, "abs", decimalDesc, nil, ref(delta))
		c.ifZero(0x38, best, replace)
		order := c.decimalPair("compareTo", "I", delta, closest)
		c.ifZero(0x38, order, tie)
		c.ifZero(0x3c, order, skip)
		c.jump(replace)
		c.mark(tie)
		digits := c.call(invokeVirtual, decimalDesc, "unscaledValue", bigDesc, nil, ref(candidate))
		odd := c.call(invokeVirtual, bigDesc, "testBit", "Z", []string{"I"}, ref(digits), word(c.const32(0)))
		c.ifZero(0x39, odd, skip)
		c.mark(replace)
		c.move(best, ref(candidate))
		c.move(closest, ref(delta))
		c.mark(skip)
	}
	c.next = base
	c.ifZero(0x39, best, chosen)
	c.emit(0x90|uint16(precision)<<8, uint16(precision)|uint16(one)<<8)
	c.ifPair(0x37, word(precision), word(maxDigits), loop)
	c.unreachable()
	c.mark(chosen)
	// best is nonnull on the only edge reaching this point.
	final := c.call(invokeVirtual, decimalDesc, "stripTrailingZeros", decimalDesc, nil, ref(best))
	n := c.intBinary(0x91, c.decimalInt("precision", final), c.decimalInt("scale", final))
	scientific, formatted := &label{}, &label{}
	out := c.take(1)
	c.ifPair(0x37, word(n), word(c.const32(-6)), scientific)
	c.ifPair(0x36, word(n), word(c.const32(21)), scientific)
	c.move(out, ref(c.call(invokeVirtual, decimalDesc, "toPlainString", stringDesc, nil, ref(final))))
	c.jump(formatted)
	c.mark(scientific)
	text := c.objectString(final)
	c.move(out, ref(c.call(invokeVirtual, stringDesc, "replace", stringDesc, []string{"C", "C"},
		ref(text), word(c.const32('E')), word(c.const32('e')))))
	c.mark(formatted)
	positive := &label{}
	c.ifZero(0x3b, sign, positive)
	c.move(out, ref(c.concat(c.string("-"), out)))
	c.mark(positive)
	c.ret(stringDesc, out)
}
