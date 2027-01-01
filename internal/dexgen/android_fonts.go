package dexgen

import "github.com/AurielSolaris/runescript/internal/types"

const (
	typefaceDesc     = "Landroid/graphics/Typeface;"
	androidResDesc   = "Landroid/content/res/Resources;"
	fileDesc         = "Ljava/io/File;"
	fileOutputStream = "Ljava/io/FileOutputStream;"
)

func (b *program) androidFontMethod() *methodRef {
	if b.android.loadFont != nil {
		return b.android.loadFont
	}
	c := b.androidMethod(b.class, "loadResourceFont", typefaceDesc, 0x000a, false, stringDesc)
	b.android.loadFont = c.m.ref
	c.nonnull(8)
	activity := c.staticGet(b.android.activity)
	res := c.call(invokeVirtual, contextDesc, "getResources", androidResDesc, nil, ref(activity))
	pkg := c.call(invokeVirtual, contextDesc, "getPackageName", stringDesc, nil, ref(activity))
	id := c.call(invokeVirtual, androidResDesc, "getIdentifier", "I", []string{stringDesc, stringDesc, stringDesc},
		ref(res), ref(8), ref(c.string("font")), ref(pkg))
	invalid, legacy, loaded := &label{}, &label{}, &label{}
	font := c.take(1)
	c.ifZero(0x38, id, invalid)
	start := c.pc()
	c.ifPair(0x34, word(c.androidSDK()), word(c.const32(26)), legacy)
	c.move(font, ref(c.call(invokeVirtual, androidResDesc, "getFont", typefaceDesc, []string{"I"}, ref(res), word(id))))
	c.jump(loaded)
	c.mark(legacy)
	c.move(font, ref(c.invoke(invokeStatic, b.androidLegacyFontMethod(), ref(res), word(id))))
	c.mark(loaded)
	end := c.pc()
	c.ifZero(0x38, font, invalid)
	fallback := c.staticGet(c.d.field(typefaceDesc, "DEFAULT", typefaceDesc))
	c.ifPair(0x32, ref(font), ref(fallback), invalid)
	c.ret(typefaceDesc, font)

	failed := &label{pc: c.pc(), bound: true}
	exception := c.take(1)
	c.emit(0x0d | uint16(exception)<<8) // move-exception
	c.mark(invalid)
	message := c.concat(c.string("android.loadFont: cannot load font resource "), 8)
	c.throw(c.newError(types.ArgumentErrorT, message, c.boxInt(c.const32(4))))
	c.protect(start, end, []catchLabel{{"Ljava/lang/RuntimeException;", failed}, {"Ljava/io/IOException;", failed}})
	c.finishRegions()
	c.finish()
	return c.m.ref
}

// API 23–25 can resolve a compiled font resource and open its raw bytes.
// Typeface on those releases accepts a file path, so only the private
// temporary copy is passed to the platform font parser.
func (b *program) androidLegacyFontMethod() *methodRef {
	c := b.androidMethod(b.class, "loadLegacyFont", typefaceDesc, 0x000a, false, androidResDesc, "I")
	activity := c.staticGet(b.android.activity)
	cache := c.call(invokeVirtual, contextDesc, "getCacheDir", fileDesc, nil, ref(activity))
	file := c.call(invokeStatic, fileDesc, "createTempFile", fileDesc, []string{stringDesc, stringDesc, fileDesc},
		ref(c.string("rune-font-")), ref(c.string(".tmp")), ref(cache))
	font := c.take(1)
	c.finallyDo(func() {
		in := c.call(invokeVirtual, androidResDesc, "openRawResource", inputStream, []string{"I"}, ref(8), word(9))
		c.finallyDo(func() {
			out := c.new(fileOutputStream)
			c.call(invokeDirect, fileOutputStream, "<init>", "V", []string{fileDesc}, ref(out), ref(file))
			c.finallyDo(func() {
				buffer := c.array(byteArray, c.const32(4096))
				loop, done := &label{}, &label{}
				c.mark(loop)
				count := c.call(invokeVirtual, inputStream, "read", "I", []string{byteArray}, ref(in), ref(buffer))
				c.ifZero(0x3a, count, done)
				c.call(invokeVirtual, outputStream, "write", "V", []string{byteArray, "I", "I"},
					ref(out), ref(buffer), word(c.const32(0)), word(count))
				c.jump(loop)
				c.mark(done)
			}, func() { c.call(invokeVirtual, outputStream, "close", "V", nil, ref(out)) })
		}, func() { c.call(invokeVirtual, inputStream, "close", "V", nil, ref(in)) })
		c.move(font, ref(c.call(invokeStatic, typefaceDesc, "createFromFile", typefaceDesc, []string{fileDesc}, ref(file))))
	}, func() { c.call(invokeVirtual, fileDesc, "delete", "Z", nil, ref(file)) })
	c.ret(typefaceDesc, font)
	c.finishRegions()
	c.finish()
	return c.m.ref
}
