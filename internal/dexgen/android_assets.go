package dexgen

import "github.com/AurielSolaris/runescript/internal/types"

func (b *program) androidAssetMethod() *methodRef {
	if b.android.assetText != nil {
		return b.android.assetText
	}
	const assets = "Landroid/content/res/AssetManager;"
	const ioError = "Ljava/io/IOException;"
	c := b.androidMethod(b.class, "readAssetText", stringDesc, 0x000a, false, stringDesc)
	b.android.assetText = c.m.ref
	c.nonnull(8)
	manager := c.call(invokeVirtual, contextDesc, "getAssets", assets, nil, ref(c.staticGet(b.android.activity)))
	openStart := c.pc()
	stream := c.call(invokeVirtual, assets, "open", inputStream, []string{stringDesc}, ref(manager), ref(8))
	readStart := c.pc()
	total := c.const32(0)
	data := c.readStream(stream, total, func() {
		ok := &label{}
		c.ifPair(0x37, word(total), word(c.const32(1<<20)), ok)
		c.fault(types.ArgumentErrorT, 4, "android.assetText: asset exceeds 1 MiB")
		c.mark(ok)
	})
	closeStart := c.pc()
	c.call(invokeVirtual, inputStream, "close", "V", nil, ref(stream))
	closeEnd := c.pc()
	const charset = "Ljava/nio/charset/Charset;"
	text := c.new(stringDesc)
	utf8 := c.staticGet(c.d.field("Ljava/nio/charset/StandardCharsets;", "UTF_8", charset))
	c.call(invokeDirect, stringDesc, "<init>", "V", []string{byteArray, charset}, ref(text), ref(data), ref(utf8))
	c.ret(stringDesc, text)

	// A read failure needs to close the open stream. Preserve a RuneScript
	// size diagnostic or translate a platform IOException after cleanup.
	readFailed := &label{pc: c.pc(), bound: true}
	failure := c.take(1)
	c.emit(0x0d | uint16(failure)<<8)
	readCleanup := c.pc()
	c.call(invokeVirtual, inputStream, "close", "V", nil, ref(stream))
	readCleaned := c.pc()
	c.fault(types.ArgumentErrorT, 4, "android.assetText: cannot read asset")
	rethrow := &label{pc: c.pc(), bound: true}
	c.emit(0x0d | uint16(failure)<<8)
	cleanup := c.pc()
	c.call(invokeVirtual, inputStream, "close", "V", nil, ref(stream))
	cleaned := c.pc()
	c.throw(failure)
	suppress := &label{pc: c.pc(), bound: true}
	ignored := c.take(1)
	c.emit(0x0d | uint16(ignored)<<8)
	c.throw(failure)
	ioFailed := &label{pc: c.pc(), bound: true}
	c.emit(0x0d | uint16(failure)<<8)
	c.fault(types.ArgumentErrorT, 4, "android.assetText: cannot open or close asset")
	c.protect(openStart, readStart, []catchLabel{{ioError, ioFailed}})
	c.protect(readStart, closeStart, []catchLabel{{ioError, readFailed}, {"Ljava/lang/Throwable;", rethrow}})
	c.protect(closeStart, closeEnd, []catchLabel{{ioError, ioFailed}})
	c.protect(readCleanup, readCleaned, []catchLabel{{ioError, ioFailed}})
	c.protect(cleanup, cleaned, []catchLabel{{ioError, suppress}})
	c.finishRegions()
	c.finish()
	return c.m.ref
}
