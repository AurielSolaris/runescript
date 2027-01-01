package dexgen

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// sort takes a snapshot, then commits only after all comparisons succeed.
// The generated helper follows the reference runtime's top-down merge order
// so stateful user comparators observe the same arguments in the same order.
func (c *compiler) sort(list register, n *ir.ArrayCall, args []register) {
	var compareType *types.Type
	fn := c.const32(0)
	if len(args) != 0 {
		compareType = n.Args[0].Type()
		fn = args[0]
	}
	name := fmt.Sprintf("mergeSort$%05d", len(c.b.class.methods))
	helper := c.d.method(programClass, name, "V", listDesc, listDesc, "I", "I", objectArray)
	m := &method{ref: helper, flags: 0x000a}
	c.b.class.methods = append(c.b.class.methods, m)
	sort := compiler{b: c.b, site: n.Site}
	sort.init(c.d, m, 5)
	sort.emitSort(n.X.Type().Elem, compareType)
	sort.finish()

	work, tmp := c.new(listDesc), c.new(listDesc)
	for _, copy := range []register{work, tmp} {
		c.call(invokeDirect, listDesc, "<init>", "V", []string{"Ljava/util/Collection;"}, ref(copy), ref(list))
	}
	c.invoke(invokeStatic, helper, ref(work), ref(tmp), word(c.const32(0)), word(c.listSize(work)), ref(fn))
	c.call(invokeVirtual, listDesc, "clear", "V", nil, ref(list))
	c.call(invokeVirtual, listDesc, "addAll", "Z", []string{"Ljava/util/Collection;"}, ref(list), ref(work))
}

func (c *compiler) emitSort(elem, compareType *types.Type) {
	const data, temp, lo, hi, fn register = 8, 9, 10, 11, 12
	c.parameter(data, 'L')
	c.parameter(temp, 'L')
	c.parameter(lo, 'I')
	c.parameter(hi, 'I')
	c.parameter(fn, 'L')
	c.pos(c.site)
	span := c.intBinary(0x91, hi, lo)
	done := &label{}
	c.ifPair(0x34, word(span), word(c.const32(2)), done)
	half := c.intBinary(0x99, span, c.const32(1))
	mid := c.intBinary(0x90, lo, half)
	c.invoke(invokeStatic, c.m.ref, ref(data), ref(temp), word(lo), word(mid), ref(fn))
	c.invoke(invokeStatic, c.m.ref, ref(data), ref(temp), word(mid), word(hi), ref(fn))

	i, j, k := c.take(1), c.take(1), c.take(1)
	c.move(i, word(lo))
	c.move(j, word(mid))
	c.move(k, word(lo))
	head, left, right, onlyRight, onlyLeft, merged := &label{}, &label{}, &label{}, &label{}, &label{}, &label{}
	c.mark(head)
	c.ifPair(0x35, word(i), word(mid), onlyRight)
	c.ifPair(0x35, word(j), word(hi), onlyLeft)
	x, y := c.listGet(data, j, elem), c.listGet(data, i, elem)
	if compareType != nil {
		result := c.dispatchedValue(fn, compareType, []operand{ref(x), ref(y)})
		c.nonnull(result)
		c.ifZero(0x39, c.call(invokeVirtual, boolDesc, "booleanValue", "Z", nil, ref(result)), right)
	} else {
		c.nonnull(x)
		c.nonnull(y)
		if elem.Kind == types.String {
			c.ifZero(0x3a, c.compareBytes(c.utf8(x), c.utf8(y)), right)
		} else {
			c.compareValues(ir.OpLess, elem, x, y, right)
		}
	}
	c.jump(left)
	c.mark(onlyRight)
	c.ifPair(0x35, word(j), word(hi), merged)
	c.jump(right)
	c.mark(onlyLeft)
	c.ifPair(0x35, word(i), word(mid), merged)
	c.mark(left)
	c.listWrite(temp, k, c.listGet(data, i, elem))
	c.increment(i)
	c.increment(k)
	c.jump(head)
	c.mark(right)
	c.listWrite(temp, k, c.listGet(data, j, elem))
	c.increment(j)
	c.increment(k)
	c.jump(head)

	c.mark(merged)
	c.move(k, word(lo))
	copy := &label{}
	c.mark(copy)
	c.ifPair(0x35, word(k), word(hi), done)
	c.listWrite(data, k, c.listGet(temp, k, elem))
	c.increment(k)
	c.jump(copy)
	c.mark(done)
	c.ret("V", 0)
}
func (c *compiler) listWrite(list, index, value register) {
	c.call(invokeVirtual, listDesc, "set", objectDesc, []string{"I", objectDesc}, ref(list), word(index), ref(value))
}
func (c *compiler) increment(r register) {
	c.emit(0xd8|uint16(r)<<8, uint16(r)|0x0100)
}
