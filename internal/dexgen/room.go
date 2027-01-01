package dexgen

import (
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

const (
	databaseDesc  = "Landroid/database/sqlite/SQLiteDatabase;"
	cursorDesc    = "Landroid/database/Cursor;"
	stringArray   = "[Ljava/lang/String;"
	throwableDesc = "Ljava/lang/Throwable;"
)

func (c *compiler) roomCall(n *ir.CallNative) register {
	if c.b.android == nil {
		unsupported(n.Site, "rune:room requires build --target apk")
	}
	args := make([]operand, len(n.Args))
	for i, arg := range n.Args {
		value := c.val(arg)
		c.nonnull(value)
		args[i] = ref(value)
	}
	c.pos(n.Site)
	return c.invoke(invokeStatic, c.b.roomMethod(n.Func.Name), args...)
}

func (b *program) roomMethod(name string) *methodRef {
	if b.roomMethods == nil {
		b.roomMethods = map[string]*methodRef{}
	}
	if found := b.roomMethods[name]; found != nil {
		return found
	}
	params, result := []string{databaseDesc}, "V"
	switch name {
	case "open":
		params, result = []string{stringDesc}, databaseDesc
	case "version":
		result = bigDesc
	case "setVersion":
		params = append(params, bigDesc)
	case "execute", "query":
		params = append(params, stringDesc, listDesc)
		if name == "query" {
			result = listDesc
		}
	case "transaction":
		params = append(params, objectArray)
	}
	c := b.androidMethod(b.class, "room$"+name, result, 0x000a, false, params...)
	b.roomMethods[name] = c.m.ref
	start := c.pc()
	var output register
	switch name {
	case "open":
		output = c.openRoom()
	case "close":
		c.call(invokeVirtual, databaseDesc, "close", "V", nil, ref(8))
	case "version":
		output = c.boxInt(c.call(invokeVirtual, databaseDesc, "getVersion", "I", nil, ref(8)))
	case "setVersion":
		invalid, valid := &label{}, &label{}
		c.ifZero(0x3a, c.bigUnary("signum", "I", 9), invalid)
		c.ifPair(0x37, word(c.bigUnary("bitLength", "I", 9)), word(c.const32(31)), valid)
		c.mark(invalid)
		c.fault(types.ArgumentErrorT, 4, "room.setVersion: expected a nonnegative 32-bit version")
		c.mark(valid)
		c.call(invokeVirtual, databaseDesc, "setVersion", "V", []string{"I"}, ref(8), word(c.intValue(9)))
	case "execute":
		values := c.call(invokeVirtual, listDesc, "toArray", objectArray, nil, ref(10))
		c.call(invokeVirtual, databaseDesc, "execSQL", "V", []string{stringDesc, objectArray}, ref(8), ref(9), ref(values))
	case "query":
		output = c.queryRoom()
	case "transaction":
		c.call(invokeVirtual, databaseDesc, "beginTransaction", "V", nil, ref(8))
		c.roomFinally(func() {
			c.dispatchedValue(9, types.NewFunc(nil, types.VoidT), nil)
			c.call(invokeVirtual, databaseDesc, "setTransactionSuccessful", "V", nil, ref(8))
		}, func() { c.call(invokeVirtual, databaseDesc, "endTransaction", "V", nil, ref(8)) })
	}
	end := c.pc()
	c.ret(result, output)
	failed := &label{pc: c.pc(), bound: true}
	exception := c.take(1)
	c.emit(0x0d | uint16(exception)<<8)
	message := c.call(invokeVirtual, throwableDesc, "getMessage", stringDesc, nil, ref(exception))
	c.throw(c.newError(types.ErrorT, c.concat(c.string("room."+name+": "), c.objectString(message)), c.boxInt(c.const32(4))))
	c.protect(start, end, []catchLabel{
		{"Landroid/database/SQLException;", failed},
		{"Ljava/lang/IllegalStateException;", failed},
		{"Ljava/lang/IllegalArgumentException;", failed},
	})
	c.finishRegions()
	c.finish()
	return c.m.ref
}

func (c *compiler) openRoom() register {
	valid := &label{}
	matches := c.call(invokeVirtual, stringDesc, "matches", "Z", []string{stringDesc},
		ref(8), ref(c.string("[A-Za-z0-9][A-Za-z0-9_.-]{0,100}")))
	c.ifZero(0x39, matches, valid)
	c.fault(types.ArgumentErrorT, 4, "room.open: expected a simple database filename")
	c.mark(valid)
	return c.call(invokeVirtual, contextDesc, "openOrCreateDatabase", databaseDesc,
		[]string{stringDesc, "I", "Landroid/database/sqlite/SQLiteDatabase$CursorFactory;"},
		ref(c.staticGet(c.b.android.activity)), ref(8), word(c.const32(0)), ref(c.const32(0)))
}

func (c *compiler) queryRoom() register {
	strings := c.array(stringArray, c.const32(0))
	args := c.cast(c.call(invokeVirtual, listDesc, "toArray", objectArray, []string{objectArray}, ref(10), ref(strings)), stringArray)
	cursor := c.call(invokeVirtual, databaseDesc, "rawQuery", cursorDesc, []string{stringDesc, stringArray}, ref(8), ref(9), ref(args))
	rows := c.plainObject(listDesc)
	c.roomFinally(func() {
		count := c.call(invokeInterface, cursorDesc, "getColumnCount", "I", nil, ref(cursor))
		next, done := &label{}, &label{}
		c.mark(next)
		c.ifZero(0x38, c.call(invokeInterface, cursorDesc, "moveToNext", "Z", nil, ref(cursor)), done)
		row := c.plainObject(listDesc)
		i := c.const32(0)
		column, rowDone := &label{}, &label{}
		c.mark(column)
		c.ifPair(0x35, word(i), word(count), rowDone)
		value := c.call(invokeInterface, cursorDesc, "getString", stringDesc, []string{"I"}, ref(cursor), word(i))
		c.listAdd(row, value)
		c.increment(i)
		c.jump(column)
		c.mark(rowDone)
		c.listAdd(rows, row)
		c.jump(next)
		c.mark(done)
	}, func() { c.call(invokeInterface, cursorDesc, "close", "V", nil, ref(cursor)) })
	return rows
}

// Release an already acquired resource on all exits without replacing a
// pending exception if cleanup fails.
func (c *compiler) roomFinally(work, cleanup func()) {
	start := c.pc()
	work()
	end := c.pc()
	cleanup()
	done := &label{}
	c.jump(done)
	failed := &label{pc: c.pc(), bound: true}
	pending := c.take(1)
	c.emit(0x0d | uint16(pending)<<8)
	cleanupStart := c.pc()
	cleanup()
	cleanupEnd := c.pc()
	c.throw(pending)
	ignore := &label{pc: c.pc(), bound: true}
	suppressed := c.take(1)
	c.emit(0x0d | uint16(suppressed)<<8)
	c.throw(pending)
	c.mark(done)
	c.protect(start, end, []catchLabel{{throwableDesc, failed}})
	c.protect(cleanupStart, cleanupEnd, []catchLabel{{throwableDesc, ignore}})
}
