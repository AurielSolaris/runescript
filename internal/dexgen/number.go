package dexgen

import (
	"fmt"
	"math/big"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

var comparisons = map[ir.Operator]uint16{
	ir.OpEqual: 0x38, ir.OpNotEqual: 0x39, ir.OpLess: 0x3a, ir.OpGreaterEqual: 0x3b, ir.OpGreater: 0x3c, ir.OpLessEqual: 0x3d,
}

func (c *compiler) boxBool(r register) register {
	return c.call(invokeStatic, boolDesc, "valueOf", boolDesc, []string{"Z"}, word(r))
}
func (c *compiler) boxInt(r register) register {
	v := c.take(2)
	c.move(4, word(r))
	c.emit(0x4081)
	c.move(v, wide(0))
	return c.call(invokeStatic, bigDesc, "valueOf", bigDesc, []string{"J"}, wide(v))
}
func (c *compiler) boxFloat(r register) register {
	return c.call(invokeStatic, floatDesc, "valueOf", floatDesc, []string{"D"}, wide(r))
}
func (c *compiler) bigConst(s string) register {
	// Small and signed 64-bit literals use the platform's valueOf path.
	n, _ := new(big.Int).SetString(s, 10)
	if n.IsInt64() {
		return c.call(invokeStatic, bigDesc, "valueOf", bigDesc, []string{"J"}, wide(c.const64(uint64(n.Int64()))))
	}
	out := c.new(bigDesc)
	c.call(invokeDirect, bigDesc, "<init>", "V", []string{stringDesc}, ref(out), ref(c.string(s)))
	return out
}
func (c *compiler) intValue(r register) register {
	return c.call(invokeVirtual, bigDesc, "intValue", "I", nil, ref(r))
}
func (c *compiler) floatValue(r register) register {
	return c.call(invokeVirtual, floatDesc, "doubleValue", "D", nil, ref(r))
}
func (c *compiler) bigUnary(name, result string, r register) register {
	return c.call(invokeVirtual, bigDesc, name, result, nil, ref(r))
}
func (c *compiler) bigBinary(name, result string, x, y register) register {
	return c.call(invokeVirtual, bigDesc, name, result, []string{bigDesc}, ref(x), ref(y))
}
func (c *compiler) compare(n *ir.Compare, yes *label) {
	x, y := c.val(n.X), c.val(n.Y)
	c.compareValues(n.Op, n.X.Type(), x, y, yes)
}
func (c *compiler) compareValues(op ir.Operator, t *types.Type, x, y register, yes *label) {
	no := &label{}
	if t.Kind == types.Class {
		c.ifPair(comparisons[op]-6, ref(x), ref(y), yes)
		return
	}
	if op == ir.OpEqual {
		bothPresent := &label{}
		c.ifZero(0x39, x, bothPresent)
		c.ifZero(0x38, y, yes)
		c.jump(no)
		c.mark(bothPresent)
		c.ifZero(0x38, y, no)
	} else if op == ir.OpNotEqual {
		bothPresent := &label{}
		c.ifZero(0x39, x, bothPresent)
		c.ifZero(0x39, y, yes)
		c.jump(no)
		c.mark(bothPresent)
		c.ifZero(0x38, y, yes)
	} else {
		c.ifZero(0x38, x, no)
		c.ifZero(0x38, y, no)
	}

	switch t.Kind {
	case types.Signed, types.Unsigned, types.Char:
		c.ifZero(comparisons[op], c.bigBinary("compareTo", "I", x, y), yes)
	case types.Float:
		a, b := c.floatValue(x), c.floatValue(y)
		opcode := uint16(0x2f) // cmpl-double: NaN is negative
		if op == ir.OpLess || op == ir.OpLessEqual {
			opcode = 0x30
		}
		result := c.take(1)
		c.emit(opcode|uint16(result)<<8, uint16(a)|uint16(b)<<8)
		c.ifZero(comparisons[op], result, yes)
	case types.Bool, types.String:
		if op != ir.OpEqual && op != ir.OpNotEqual {
			unsupported(c.site, "ordering comparison of %s", t)
		}
		value := c.call(invokeVirtual, desc(t), "equals", "Z", []string{objectDesc}, ref(x), ref(y))
		if op == ir.OpEqual {
			c.ifZero(0x39, value, yes)
		} else {
			c.ifZero(0x38, value, yes)
		}
	case types.Struct:
		for i, f := range t.Fields {
			offset := c.const32(int32(i))
			a, b := c.arrayGet(x, offset, desc(f.Type)), c.arrayGet(y, offset, desc(f.Type))
			diff := no
			if op == ir.OpNotEqual {
				diff = yes
			}
			c.compareValues(ir.OpNotEqual, f.Type, a, b, diff)
		}
		if op == ir.OpEqual {
			c.jump(yes)
		}
	default:
		unsupported(c.site, "comparison of %s", t)
	}
	c.mark(no)
}

func (c *compiler) arith(n *ir.Arith) register {
	x, y := c.val(n.X), c.val(n.Y)
	c.pos(n.Site)
	if n.T.Kind == types.Float {
		x, y = c.floatValue(x), c.floatValue(y)
		op := map[ir.Operator]uint16{ir.OpAdd: 0xab, ir.OpSub: 0xac, ir.OpMul: 0xad, ir.OpDiv: 0xae}[n.Op]
		r := c.take(2)
		c.emit(op|uint16(r)<<8, uint16(x)|uint16(y)<<8)
		return c.boxFloat(c.roundFloat(r, n.T))
	}
	if op, ok := fastSignedOperation(n); ok {
		return c.signedArith(n, op, x, y)
	}
	name := map[ir.Operator]string{ir.OpAdd: "add", ir.OpSub: "subtract", ir.OpMul: "multiply", ir.OpDiv: "divide", ir.OpMod: "remainder"}[n.Op]
	if n.Op == ir.OpDiv || n.Op == ir.OpMod {
		good := &label{}
		c.ifZero(0x39, c.bigUnary("signum", "I", y), good)
		c.fault(types.RangeErrorT, 3, "integer division by zero")
		c.mark(good)
	}
	r := c.bigBinary(name, bigDesc, x, y)
	c.rangeCheck(r, n.T, n.Wide, func() {
		c.arithmeticOverflow(n, x, y, r)
	})
	return r
}

// Non-widened signed operands of at most 32 bits have a product,
// sum and difference representable in a signed 64-bit DEX register pair.
func fastSignedOperation(n *ir.Arith) (uint16, bool) {
	if n.T.Kind != types.Signed || types.IntBits(n.T) > 32 {
		return 0, false
	}
	for _, operand := range []ir.Expr{n.X, n.Y} {
		for {
			required, ok := operand.(*ir.RequireValue)
			if !ok {
				break
			}
			operand = required.X
		}
		if a, ok := operand.(*ir.Arith); ok && a.Wide {
			return 0, false
		}
	}
	switch n.Op {
	case ir.OpAdd:
		return 0x9b, true
	case ir.OpSub:
		return 0x9c, true
	case ir.OpMul:
		return 0x9d, true
	default:
		return 0, false
	}
}
func (c *compiler) signedArith(n *ir.Arith, op uint16, x, y register) register {
	a, b := c.bigUnary("longValue", "J", x), c.bigUnary("longValue", "J", y)
	raw := c.take(2)
	c.emit(op|uint16(raw)<<8, uint16(a)|uint16(b)<<8)
	if !n.Wide {
		signed := int64(1) << uint(types.IntBits(n.T)-1)
		bad, good := &label{}, &label{}
		compare := c.take(1)
		minimum, maximum := c.const64(uint64(-signed)), c.const64(uint64(signed-1))
		c.emit(0x31|uint16(compare)<<8, uint16(raw)|uint16(minimum)<<8)
		c.ifZero(0x3a, compare, bad)
		c.emit(0x31|uint16(compare)<<8, uint16(raw)|uint16(maximum)<<8)
		c.ifZero(0x3d, compare, good)
		c.mark(bad)
		base := c.next
		c.arithmeticOverflow(n, x, y, c.boxLong(raw))
		c.next = base
		c.mark(good)
	}
	return c.boxLong(raw)
}
func (c *compiler) boxLong(r register) register {
	return c.call(invokeStatic, bigDesc, "valueOf", bigDesc, []string{"J"}, wide(r))
}
func (c *compiler) arithmeticOverflow(n *ir.Arith, x, y, r register) {
	text := " does not fit in '" + n.T.Name + "'"
	if n.Wide {
		text = " is beyond the int64 range of intermediate results"
	}
	message := c.concatParts(c.string("integer overflow: "), c.objectString(x), c.string(" "+n.Op.String()+" "),
		c.objectString(y), c.string(" = "), c.objectString(r), c.string(text))
	c.throw(c.newError(types.RangeErrorT, message, c.boxInt(c.const32(2))))
}
func (c *compiler) rangeCheck(r register, t *types.Type, isWide bool, failed func()) {
	bits := types.IntBits(t)
	unsigned := t.Kind == types.Unsigned
	if isWide {
		bits, unsigned = 64, false
	}
	if !unsigned {
		bits--
	}
	bad, good := &label{}, &label{}
	base := c.next
	if unsigned {
		c.ifZero(0x3a, c.bigUnary("signum", "I", r), bad)
	}
	c.ifPair(0x37, word(c.bigUnary("bitLength", "I", r)), word(c.const32(int32(bits))), good)
	c.mark(bad)
	c.next = base
	failed()
	c.mark(good)
	c.next = base
}
func (c *compiler) bits(n *ir.Bits) register {
	x, y := c.val(n.X), c.val(n.Y)
	name := map[ir.Operator]string{ir.OpAndBits: "and", ir.OpOrBits: "or", ir.OpXor: "xor"}[n.Op]
	return c.bigBinary(name, bigDesc, x, y)
}
func (c *compiler) complement(n *ir.Complement) register {
	x := c.val(n.X)
	t := n.Type()
	if t.Kind == types.Unsigned {
		mask := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), uint(types.IntBits(t))), big.NewInt(1))
		return c.bigBinary("xor", bigDesc, x, c.bigConst(mask.String()))
	}
	return c.bigUnary("not", bigDesc, x)
}
func (c *compiler) shift(n *ir.Shift) register {
	x, count := c.val(n.X), c.val(n.Count)
	c.pos(n.Site)
	bits := types.IntBits(n.Type())
	bad, good := &label{}, &label{}
	c.ifZero(0x3a, c.bigUnary("signum", "I", count), bad)
	c.ifZero(0x3a, c.bigBinary("compareTo", "I", count, c.boxInt(c.const32(int32(bits)))), good)
	c.mark(bad)
	msg := c.concatParts(c.string("shift count "), c.objectString(count), c.string(fmt.Sprintf(
		" is out of range for '%s' (0 to %d)", n.Type().Name, bits-1)))
	c.throw(c.newError(types.RangeErrorT, msg, c.boxInt(c.const32(12))))
	c.mark(good)
	name := "shiftRight"
	if n.Op == ir.OpShiftLeft {
		name = "shiftLeft"
	}
	r := c.call(invokeVirtual, bigDesc, name, bigDesc, []string{"I"}, ref(x), word(c.intValue(count)))
	if n.Op == ir.OpShiftLeft {
		c.rangeCheck(r, n.Type(), false, func() {
			msg := c.concatParts(c.string("integer overflow: "), c.objectString(x), c.string(" << "),
				c.objectString(count), c.string(" = "), c.objectString(r), c.string(" does not fit in '"+n.Type().Name+"'"))
			c.throw(c.newError(types.RangeErrorT, msg, c.boxInt(c.const32(2))))
		})
	}
	return r
}
func (c *compiler) roundFloat(v register, t *types.Type) register {
	if t.Bits != 32 {
		return v
	}
	c.move(4, wide(v))
	c.emit(0x408c, 0x0089) // double-to-float v0,v4; float-to-double v0,v0
	out := c.take(2)
	c.move(out, wide(0))
	return out
}
func (c *compiler) convert(n *ir.Convert) register {
	x := c.val(n.X)
	src, t := n.X.Type(), n.To
	c.pos(n.Site)
	switch t.Kind {
	case types.Class, types.Error:
		return c.cast(x, desc(t))
	case types.String:
		return c.valueString(x, src)
	case types.Bool:
		if src.Kind == types.Bool {
			return x
		}
		yes, done := &label{}, &label{}
		r := c.take(1)
		c.ifZero(0x39, c.stringEquals(x, c.string("true")), yes)
		ok := &label{}
		c.ifZero(0x39, c.stringEquals(x, c.string("false")), ok)
		c.conversionFault(types.TypeErrorT, x, src, t, "not 'true' or 'false'")
		c.mark(ok)
		c.move(r, ref(c.boxBool(c.const32(0))))
		c.jump(done)
		c.mark(yes)
		c.move(r, ref(c.boxBool(c.const32(1))))
		c.mark(done)
		return r
	case types.Signed, types.Unsigned:
		var v register
		switch src.Kind {
		case types.Signed, types.Unsigned, types.Char:
			v = x
		case types.Float:
			d := c.floatValue(x)
			invalid, ok := &label{}, &label{}
			c.ifZero(0x39, c.call(invokeStatic, floatDesc, "isNaN", "Z", []string{"D"}, wide(d)), invalid)
			c.ifZero(0x38, c.call(invokeStatic, floatDesc, "isInfinite", "Z", []string{"D"}, wide(d)), ok)
			c.mark(invalid)
			c.conversionFault(types.RangeErrorT, x, src, t, "out of range")
			c.mark(ok)
			const decimal = "Ljava/math/BigDecimal;"
			obj := c.new(decimal)
			c.call(invokeDirect, decimal, "<init>", "V", []string{"D"}, ref(obj), wide(d))
			v = c.call(invokeVirtual, decimal, "toBigInteger", bigDesc, nil, ref(obj))
		case types.String:
			c.guardTextNumber(x, src, t, false)
			v = c.new(bigDesc)
			c.call(invokeDirect, bigDesc, "<init>", "V", []string{stringDesc}, ref(v), ref(x))
		default:
			unsupported(n.Site, "conversion from %s to %s", src, t)
		}
		c.rangeCheck(v, t, false, func() { c.conversionFault(types.RangeErrorT, x, src, t, "out of range") })
		return v
	case types.Float:
		var r register
		switch src.Kind {
		case types.Float:
			r = c.floatValue(x)
		case types.Signed, types.Unsigned:
			r = c.bigUnary("doubleValue", "D", x)
		case types.String:
			c.guardTextNumber(x, src, t, true)
			notInf, done := &label{}, &label{}
			r = c.take(2)
			c.ifZero(0x38, c.stringEquals(x, c.string("+Infinity")), notInf)
			c.move(r, wide(c.call(invokeStatic, floatDesc, "parseDouble", "D", []string{stringDesc}, ref(c.string("Infinity")))))
			c.jump(done)
			c.mark(notInf)
			c.move(r, wide(c.call(invokeStatic, floatDesc, "parseDouble", "D", []string{stringDesc}, ref(x))))
			c.mark(done)
		default:
			unsupported(n.Site, "conversion from %s to %s", src, t)
		}
		return c.boxFloat(c.roundFloat(r, t))
	case types.Char:
		return c.convertChar(x, src, t)
	default:
		unsupported(n.Site, "conversion to %s", t)
	}
	return 0
}
func (c *compiler) guardTextNumber(x register, src, t *types.Type, isFloat bool) {
	pattern, why := "[+-]?[0-9]+", "not an integer"
	if isFloat {
		pattern = "(?:NaN|[+-]?Infinity|[+-]?(?:[0-9]+(?:\\.[0-9]+)?)(?:[eE][+-]?[0-9]+)?)"
		why = "not a number"
	}
	ok := &label{}
	c.ifZero(0x39, c.call(invokeVirtual, stringDesc, "matches", "Z", []string{stringDesc}, ref(x), ref(c.string(pattern))), ok)
	c.conversionFault(types.TypeErrorT, x, src, t, why)
	c.mark(ok)
}
func (c *compiler) conversionFault(kind *types.Type, x register, src, t *types.Type, why string) {
	text := c.valueString(x, src)
	if src.Kind == types.String {
		text = c.concatParts(c.string("\""), text, c.string("\""))
	}
	msg := c.concatParts(c.string("cannot convert "), text, c.string(" to '"+t.Name+"': "+why))
	c.throw(c.newError(kind, msg, c.boxInt(c.const32(6))))
}
func (c *compiler) convertChar(x register, src, t *types.Type) register {
	if src.Kind == types.Char {
		return x
	}
	if src.Kind == types.String {
		ok := &label{}
		n := c.call(invokeVirtual, stringDesc, "length", "I", nil, ref(x))
		count := c.call(invokeVirtual, stringDesc, "codePointCount", "I", []string{"I", "I"}, ref(x), word(c.const32(0)), word(n))
		c.ifPair(0x32, word(count), word(c.const32(1)), ok)
		c.conversionFault(types.TypeErrorT, x, src, t, "not a single character")
		c.mark(ok)
		return c.boxInt(c.call(invokeVirtual, stringDesc, "codePointAt", "I", []string{"I"}, ref(x), word(c.const32(0))))
	}
	bad, ok := &label{}, &label{}
	c.ifZero(0x3a, c.bigUnary("signum", "I", x), bad)
	c.ifZero(0x3c, c.bigBinary("compareTo", "I", x, c.bigConst("1114111")), bad)
	c.ifZero(0x3a, c.bigBinary("compareTo", "I", x, c.bigConst("55296")), ok)
	c.ifZero(0x3c, c.bigBinary("compareTo", "I", x, c.bigConst("57343")), ok)
	c.mark(bad)
	c.conversionFault(types.RangeErrorT, x, src, t, "not a Unicode scalar value")
	c.mark(ok)
	return x
}
