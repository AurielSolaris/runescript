package dexgen

import (
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (c *compiler) structLit(n *ir.StructLit) register {
	r := c.array(objectArray, c.const32(int32(len(n.T.Fields))))
	base := c.next
	for _, field := range n.Inits {
		c.arrayPut(r, c.const32(int32(field.Index)), c.val(field.Value))
		c.next = base
	}
	return r
}
func (c *compiler) withField(n *ir.WithField) register {
	old := c.val(n.X)
	replacement := c.val(n.Value)
	out := c.array(objectArray, c.const32(int32(len(n.Type().Fields))))
	c.call(invokeStatic, "Ljava/lang/System;", "arraycopy", "V", []string{objectDesc, "I", objectDesc, "I", "I"},
		ref(old), word(c.const32(0)), ref(out), word(c.const32(0)), word(c.const32(int32(len(n.Type().Fields)))))
	c.arrayPut(out, c.const32(int32(n.Index)), replacement)
	return out
}
func (c *compiler) objectSet(n *ir.ObjectSet) {
	out, index := c.val(n.X), c.const32(int32(n.Index))
	if n.Compound {
		c.old = append(c.old, c.arrayGet(out, index, desc(n.X.Type().Fields[n.Index].Type)))
	}
	c.arrayPut(out, index, c.val(n.Value))
	if n.Compound {
		c.old = c.old[:len(c.old)-1]
	}
}
func (c *compiler) listSize(list register) register {
	return c.call(invokeVirtual, listDesc, "size", "I", nil, ref(list))
}
func (c *compiler) listAdd(list, value register) {
	c.call(invokeVirtual, listDesc, "add", "Z", []string{objectDesc}, ref(list), ref(value))
}
func (c *compiler) listGet(list, index register, t *types.Type) register {
	return c.cast(c.call(invokeVirtual, listDesc, "get", objectDesc, []string{"I"}, ref(list), word(index)), requireDesc(t, c.site))
}
func (c *compiler) listRemove(list, index register, t *types.Type) register {
	return c.cast(c.call(invokeVirtual, listDesc, "remove", objectDesc, []string{"I"}, ref(list), word(index)), requireDesc(t, c.site))
}
func (c *compiler) arrayLit(n *ir.ArrayLit) register {
	r := c.new(listDesc)
	c.call(invokeDirect, listDesc, "<init>", "V", []string{"I"}, ref(r), word(c.const32(int32(len(n.Elems)))))
	base := c.next
	for _, e := range n.Elems {
		c.listAdd(r, c.val(e))
		c.next = base
	}
	return r
}
func (c *compiler) checkedIndex(list, index register, insertion bool) register {
	size := c.boxInt(c.listSize(list))
	bad, good := &label{}, &label{}
	base := c.next
	c.ifZero(0x3a, c.bigUnary("signum", "I", index), bad)
	op := uint16(0x3a)
	message := " is out of range for an array of length "
	if insertion {
		op = 0x3d
		message = " is out of range for inserting into an array of length "
	}
	c.ifZero(op, c.bigBinary("compareTo", "I", index, size), good)
	c.mark(bad)
	msg := c.concatParts(c.string("index "), c.objectString(index), c.string(message), c.objectString(size))
	c.throw(c.newError(types.RangeErrorT, msg, c.boxInt(c.const32(11))))
	c.mark(good)
	c.next = base
	return c.intValue(index)
}
func (c *compiler) indexSet(n *ir.IndexSet) {
	list, index := c.val(n.X), c.val(n.I)
	c.pos(n.Site)
	if n.Compound {
		c.old = append(c.old, c.listGet(list, c.checkedIndex(list, index, false), n.X.Type().Elem))
	}
	value := c.val(n.Value)
	if n.Compound {
		c.old = c.old[:len(c.old)-1]
	}
	c.call(invokeVirtual, listDesc, "set", objectDesc, []string{"I", objectDesc},
		ref(list), word(c.checkedIndex(list, index, false)), ref(value))
}
func (c *compiler) arrayCall(n *ir.ArrayCall) register {
	list := c.val(n.X)
	args := make([]register, len(n.Args))
	for i, arg := range n.Args {
		args[i] = c.val(arg)
	}
	c.pos(n.Site)
	switch n.Method {
	case "insert":
		c.call(invokeVirtual, listDesc, "add", "V", []string{"I", objectDesc}, ref(list), word(c.checkedIndex(list, args[0], true)), ref(args[1]))
	case "removeAt":
		return c.listRemove(list, c.checkedIndex(list, args[0], false), n.Type())
	case "slice":
		lo, hi := args[0], args[1]
		size := c.boxInt(c.listSize(list))
		bad, good := &label{}, &label{}
		c.ifZero(0x3a, c.bigUnary("signum", "I", lo), bad)
		c.ifZero(0x3c, c.bigBinary("compareTo", "I", lo, hi), bad)
		c.ifZero(0x3d, c.bigBinary("compareTo", "I", hi, size), good)
		c.mark(bad)
		msg := c.concatParts(c.string("slice ["), c.objectString(lo), c.string(", "), c.objectString(hi),
			c.string(") is out of range for an array of length "), c.objectString(size))
		c.throw(c.newError(types.RangeErrorT, msg, c.boxInt(c.const32(11))))
		c.mark(good)
		view := c.call(invokeVirtual, listDesc, "subList", "Ljava/util/List;", []string{"I", "I"}, ref(list), word(c.intValue(lo)), word(c.intValue(hi)))
		out := c.new(listDesc)
		c.call(invokeDirect, listDesc, "<init>", "V", []string{"Ljava/util/Collection;"}, ref(out), ref(view))
		return out
	case "sort":
		c.sort(list, n, args)
	case "reverse":
		c.call(invokeStatic, "Ljava/util/Collections;", "reverse", "V", []string{"Ljava/util/List;"}, ref(list))
	case "indexOf", "contains":
		i, size := c.const32(0), c.listSize(list)
		head, found, stop := &label{}, &label{}, &label{}
		c.mark(head)
		c.ifPair(0x35, word(i), word(size), stop)
		c.compareValues(ir.OpEqual, n.X.Type().Elem, c.listGet(list, i, n.X.Type().Elem), args[0], found)
		c.emit(0xd8|uint16(i)<<8, uint16(i)|0x0100)
		c.jump(head)
		c.mark(stop)
		c.move(i, word(c.const32(-1)))
		c.mark(found)
		if n.Method == "contains" {
			return c.boxBool(c.test(func(l *label) { c.ifZero(0x3b, i, l) }))
		}
		return c.boxInt(i)
	default:
		unsupported(n.Site, "array method %s", n.Method)
	}
	return 0
}

func (c *compiler) setLit(n *ir.SetLit) register {
	r := c.new(setDesc)
	c.call(invokeDirect, setDesc, "<init>", "V", nil, ref(r))
	base := c.next
	for _, e := range n.Elems {
		c.setAppend(r, c.val(e), n.T.Elem)
		c.next = base
	}
	return r
}
func (c *compiler) setValue(v register, t *types.Type) register {
	c.nonnull(v)
	if t.Kind != types.Float {
		return v
	}
	// Platform Double keys already canonicalize NaN. Normalize signed zero.
	r := c.take(1)
	c.move(r, ref(v))
	done := &label{}
	d, z := c.floatValue(v), c.const64(0)
	m := c.take(1)
	c.emit(0x2f|uint16(m)<<8, uint16(d)|uint16(z)<<8)
	c.ifZero(0x39, m, done)
	c.move(r, ref(c.boxFloat(z)))
	c.mark(done)
	return r
}
func (c *compiler) setAppend(set, v register, t *types.Type) {
	v = c.setValue(v, t)
	ok := &label{}
	c.ifZero(0x39, c.call(invokeVirtual, setDesc, "add", "Z", []string{objectDesc}, ref(set), ref(v)), ok)
	c.fault(types.ErrorT, 14, "duplicate value in set")
	c.mark(ok)
}
func (c *compiler) setCall(n *ir.SetCall) register {
	set, value := c.val(n.X), c.val(n.Value)
	c.pos(n.Site)
	if n.Method == "contains" {
		return c.boxBool(c.call(invokeVirtual, setDesc, "contains", "Z", []string{objectDesc}, ref(set), ref(c.setValue(value, n.X.Type().Elem))))
	}
	c.setAppend(set, value, n.X.Type().Elem)
	return 0
}
