package dexgen

import "github.com/AurielSolaris/runescript/internal/types"

const (
	intentDesc    = "Landroid/content/Intent;"
	uriDesc       = "Landroid/net/Uri;"
	parcelFdDesc  = "Landroid/os/ParcelFileDescriptor;"
	folderRequest = 1732
)

func (c *compiler) androidPickFolder(callback register) {
	a := c.b.android
	c.nonnull(callback)
	if a.folderCallback == nil {
		a.folderCallback = c.d.field(programClass, "folderResult", objectArray)
		c.b.class.fields = append(c.b.class.fields, &field{a.folderCallback, 0x0008})
	}
	intent := c.new(intentDesc)
	c.call(invokeDirect, intentDesc, "<init>", "V", []string{stringDesc}, ref(intent), ref(c.string("android.intent.action.OPEN_DOCUMENT_TREE")))
	c.call(invokeVirtual, intentDesc, "addFlags", intentDesc, []string{"I"}, ref(intent), word(c.const32(1)))
	c.staticSet(a.folderCallback, callback)
	c.call(invokeVirtual, activityDesc, "startActivityForResult", "V", []string{intentDesc, "I"},
		ref(c.staticGet(a.activity)), ref(intent), word(c.const32(folderRequest)))
}

func (b *program) androidFolderResult(activity *class) {
	dispatch := b.androidMethod(b.class, "dispatchFolderResult", "V", 0x0008, false, objectArray, stringDesc)
	dispatch.dispatchedValue(8, types.NewFunc([]*types.Type{types.StringT}, types.VoidT), []operand{ref(9)})
	dispatch.ret("V", 0)
	dispatch.finish()

	c := b.androidMethod(activity, "onActivityResult", "V", 0x0004, true, "I", "I", intentDesc)
	c.call(invokeSuper, activityDesc, "onActivityResult", "V", []string{"I", "I", intentDesc},
		ref(8), word(9), word(10), ref(11))
	done, invoke := &label{}, &label{}
	c.ifPair(0x33, word(9), word(c.const32(folderRequest)), done)
	c.ifPair(0x33, ref(8), ref(c.staticGet(b.android.activity)), done)
	f := c.staticGet(b.android.folderCallback)
	c.staticSet(b.android.folderCallback, c.const32(0))
	c.ifZero(0x38, f, done)
	out := c.take(1)
	c.move(out, ref(c.const32(0)))
	c.ifPair(0x33, word(10), word(c.const32(-1)), invoke)
	c.ifZero(0x38, 11, invoke)
	uri := c.call(invokeVirtual, intentDesc, "getData", uriDesc, nil, ref(11))
	c.ifZero(0x38, uri, invoke)
	c.move(out, ref(c.call(invokeVirtual, uriDesc, "toString", stringDesc, nil, ref(uri))))
	c.mark(invoke)
	c.invoke(invokeStatic, dispatch.m.ref, ref(f), ref(out))
	c.mark(done)
	c.ret("V", 0)
	c.finish()
}

func (b *program) androidDocumentFdMethod() *methodRef {
	if b.android.documentFd != nil {
		return b.android.documentFd
	}
	const documents = "Landroid/provider/DocumentsContract;"
	const resolver = "Landroid/content/ContentResolver;"
	c := b.androidMethod(b.class, "documentFolderFd", "I", 0x000a, false, stringDesc, stringDesc)
	b.android.documentFd = c.m.ref
	c.nonnull(8)
	c.nonnull(9)
	start := c.pc()
	tree := c.call(invokeStatic, uriDesc, "parse", uriDesc, []string{stringDesc}, ref(8))
	root := c.call(invokeStatic, documents, "getTreeDocumentId", stringDesc, []string{uriDesc}, ref(tree))
	children := c.call(invokeStatic, documents, "buildChildDocumentsUriUsingTree", uriDesc, []string{uriDesc, stringDesc},
		ref(tree), ref(root))
	content := c.call(invokeVirtual, contextDesc, "getContentResolver", resolver, nil, ref(c.staticGet(b.android.activity)))
	columns := c.array(stringArray, c.const32(2))
	c.arrayPut(columns, c.const32(0), c.string("document_id"))
	c.arrayPut(columns, c.const32(1), c.string("_display_name"))
	null := c.const32(0)
	cursor := c.call(invokeVirtual, resolver, "query", cursorDesc,
		[]string{uriDesc, stringArray, stringDesc, stringArray, stringDesc},
		ref(content), ref(children), ref(columns), ref(null), ref(null), ref(null))
	missing := &label{}
	c.ifZero(0x38, cursor, missing)
	id := c.take(1)
	c.move(id, ref(c.const32(0)))
	c.finallyDo(func() {
		loop, found := &label{}, &label{}
		c.mark(loop)
		c.ifZero(0x38, c.call(invokeInterface, cursorDesc, "moveToNext", "Z", nil, ref(cursor)), found)
		name := c.call(invokeInterface, cursorDesc, "getString", stringDesc, []string{"I"}, ref(cursor), word(c.const32(1)))
		equal := c.call(invokeVirtual, stringDesc, "equals", "Z", []string{objectDesc}, ref(9), ref(name))
		c.ifZero(0x38, equal, loop)
		c.move(id, ref(c.call(invokeInterface, cursorDesc, "getString", stringDesc, []string{"I"}, ref(cursor), word(c.const32(0)))))
		c.mark(found)
	}, func() { c.call(invokeInterface, cursorDesc, "close", "V", nil, ref(cursor)) })
	c.ifZero(0x38, id, missing)
	document := c.call(invokeStatic, documents, "buildDocumentUriUsingTree", uriDesc, []string{uriDesc, stringDesc}, ref(tree), ref(id))
	file := c.call(invokeVirtual, resolver, "openFileDescriptor", parcelFdDesc, []string{uriDesc, stringDesc}, ref(content), ref(document), ref(c.string("r")))
	c.ifZero(0x38, file, missing)
	result := c.call(invokeVirtual, parcelFdDesc, "detachFd", "I", nil, ref(file))
	end := c.pc()
	c.ret("I", result)
	failed := &label{pc: c.pc(), bound: true}
	err := c.take(1)
	c.emit(0x0d | uint16(err)<<8)
	c.mark(missing)
	c.ret("I", c.const32(-1))
	c.protect(start, end, []catchLabel{{"Ljava/io/IOException;", failed}, {"Ljava/lang/RuntimeException;", failed}})
	c.finishRegions()
	c.finish()
	return c.m.ref
}
