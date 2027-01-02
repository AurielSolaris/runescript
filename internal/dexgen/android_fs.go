package dexgen

import "github.com/AurielSolaris/runescript/internal/types"

func (b *program) androidFSExists() *methodRef {
	if b.android.fsExists != nil {
		return b.android.fsExists
	}
	const errnoException = "Landroid/system/ErrnoException;"
	result := boolDesc
	c := b.androidMethod(b.class, "androidFileExists", result, 0x0008, false, stringDesc)
	b.android.fsExists = c.m.ref
	c.nonnull(8)
	start := c.pc()
	c.call(invokeStatic, "Landroid/system/Os;", "stat", "Landroid/system/StructStat;", []string{stringDesc}, ref(8))
	end := c.pc()
	c.ret(result, c.boxBool(c.const32(1)))

	failed := &label{pc: c.pc(), bound: true}
	err := c.take(1)
	c.emit(0x0d | uint16(err)<<8)
	c.move(5, ref(err))
	c.emit(0x5052) // iget v0, v5, errno
	c.index(&c.d.field(errnoException, "errno", "I").symbol, false)
	code := c.take(1)
	c.move(code, word(0))
	missing := &label{}
	enoent := c.take(1)
	c.emit(0x60 | uint16(enoent)<<8) // sget
	c.index(&c.d.field("Landroid/system/OsConstants;", "ENOENT", "I").symbol, false)
	c.ifPair(0x32, word(code), word(enoent), missing)
	message := c.call(invokeVirtual, throwableDesc, "getMessage", stringDesc, nil, ref(err))
	c.throw(c.newError(types.ErrorT, c.concat(c.string("fs.exists: "), c.objectString(message)), c.boxInt(c.const32(4))))
	c.mark(missing)
	c.ret(result, c.boxBool(c.const32(0)))
	c.protect(start, end, []catchLabel{{errnoException, failed}})
	c.finishRegions()
	c.finish()
	return c.m.ref
}
