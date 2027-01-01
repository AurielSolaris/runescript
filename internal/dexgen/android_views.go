package dexgen

import (
	"github.com/AurielSolaris/runescript/internal/types"
	"github.com/AurielSolaris/runescript/stdlib"
)

// Keep validation and view creation ahead of the native tree update.
func (b *program) androidKeyedMethod() *methodRef {
	if b.android.updateKeyed != nil {
		return b.android.updateKeyed
	}
	c := b.androidMethod(b.class, "updateKeyedColumn", "V", 0x000a, false, viewDesc, listDesc, objectArray)
	b.android.updateKeyed = c.m.ref
	c.nonnull(8)
	c.nonnull(9)
	c.nonnull(10)
	tag := c.call(invokeVirtual, viewDesc, "getTag", objectDesc, nil, ref(8))
	valid := &label{}
	c.ifZero(0x39, tag, valid)
	c.fault(types.ArgumentErrorT, 4, "android.updateKeyedColumn: expected a keyed column")
	c.mark(valid)
	previous := c.cast(tag, mapDesc)
	group := c.take(1)
	c.move(group, ref(8))
	c.cast(group, groupDesc)

	keys := c.copyList(9)
	next, order, views := c.plainObject(mapDesc), c.plainObject(listDesc), c.plainObject(hashSet)
	i, size := c.const32(0), c.listSize(keys)
	loop, done := &label{}, &label{}
	c.mark(loop)
	c.ifPair(0x35, word(i), word(size), done)
	key := c.listGet(keys, i, types.StringT)
	c.nonnull(key)
	unique := &label{}
	c.ifZero(0x38, c.call(invokeVirtual, mapDesc, "containsKey", "Z", []string{objectDesc}, ref(next), ref(key)), unique)
	c.fault(types.ArgumentErrorT, 4, "android.updateKeyedColumn: duplicate key")
	c.mark(unique)
	view := c.cast(c.call(invokeVirtual, mapDesc, "get", objectDesc, []string{objectDesc}, ref(previous), ref(key)), viewDesc)
	found := &label{}
	c.ifZero(0x39, view, found)
	makeView := types.NewFunc([]*types.Type{types.StringT}, stdlib.AndroidView)
	c.move(view, ref(c.dispatchedValue(10, makeView, []operand{ref(key)})))
	c.nonnull(view)
	unparented := &label{}
	parent := c.call(invokeVirtual, viewDesc, "getParent", "Landroid/view/ViewParent;", nil, ref(view))
	c.ifZero(0x38, parent, unparented)
	c.fault(types.ArgumentErrorT, 4, "android.updateKeyedColumn: factory returned an attached View")
	c.mark(unparented)
	c.mark(found)
	distinct := &label{}
	c.ifZero(0x39, c.call(invokeVirtual, hashSet, "add", "Z", []string{objectDesc}, ref(views), ref(view)), distinct)
	c.fault(types.ArgumentErrorT, 4, "android.updateKeyedColumn: factory reused a View for different keys")
	c.mark(distinct)
	c.call(invokeVirtual, mapDesc, "put", objectDesc, []string{objectDesc, objectDesc}, ref(next), ref(key), ref(view))
	c.listAdd(order, view)
	c.increment(i)
	c.jump(loop)
	c.mark(done)
	c.call(invokeVirtual, groupDesc, "removeAllViews", "V", nil, ref(group))
	c.move(i, word(c.const32(0)))
	add, end := &label{}, &label{}
	c.mark(add)
	c.ifPair(0x35, word(i), word(size), end)
	child := c.listGet(order, i, stdlib.AndroidView)
	c.call(invokeVirtual, groupDesc, "addView", "V", []string{viewDesc}, ref(group), ref(child))
	c.increment(i)
	c.jump(add)
	c.mark(end)
	c.call(invokeVirtual, viewDesc, "setTag", "V", []string{objectDesc}, ref(8), ref(next))
	c.ret("V", 0)
	c.finish()
	return c.m.ref
}

func (c *compiler) androidResourceString(name, fallback register) register {
	const resources = "Landroid/content/res/Resources;"
	c.nonnull(name)
	activity := c.staticGet(c.b.android.activity)
	pkg := c.call(invokeVirtual, contextDesc, "getPackageName", stringDesc, nil, ref(activity))
	res := c.call(invokeVirtual, contextDesc, "getResources", resources, nil, ref(activity))
	id := c.call(invokeVirtual, resources, "getIdentifier", "I", []string{stringDesc, stringDesc, stringDesc},
		ref(res), ref(name), ref(c.string("string")), ref(pkg))
	out := c.take(1)
	c.move(out, ref(fallback))
	done := &label{}
	c.ifZero(0x38, id, done)
	c.move(out, ref(c.call(invokeVirtual, resources, "getString", stringDesc, []string{"I"}, ref(res), word(id))))
	c.mark(done)
	return out
}
