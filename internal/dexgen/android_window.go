package dexgen

const (
	contentDesc        = "Landroid/widget/FrameLayout;"
	insetsDesc         = "Landroid/view/WindowInsets;"
	insetsListener     = "Landroid/view/View$OnApplyWindowInsetsListener;"
	runeInsetsListener = "Lrunescript/generated/InsetsListener;"
)

func (b *program) androidContentField() *fieldRef {
	if b.android.content == nil {
		b.android.content = b.d.field(programClass, "content", contentDesc)
		b.class.fields = append(b.class.fields, &field{b.android.content, 0x0008})
	}
	return b.android.content
}

func (c *compiler) androidSDK() register {
	level := c.d.field("Landroid/os/Build$VERSION;", "SDK_INT", "I")
	r := c.take(1)
	c.emit(0x60 | uint16(r)<<8) // sget
	c.index(&level.symbol, false)
	return r
}

// Keep one root while routes replace its child. API 35 and newer enforce
// edge-to-edge for this target; the listener pads only the outer root so
// user padding on the mounted View is preserved.
func (c *compiler) androidContent() {
	root := c.androidWidget(contentDesc)
	c.staticSet(c.b.androidContentField(), root)
	legacy := &label{}
	c.ifPair(0x34, word(c.androidSDK()), word(c.const32(35)), legacy)
	c.b.emitAndroidInsetsListener()
	listener := c.new(runeInsetsListener)
	c.call(invokeDirect, runeInsetsListener, "<init>", "V", nil, ref(listener))
	c.call(invokeVirtual, viewDesc, "setOnApplyWindowInsetsListener", "V", []string{insetsListener}, ref(root), ref(listener))
	c.mark(legacy)
	c.call(invokeVirtual, activityDesc, "setContentView", "V", []string{viewDesc}, ref(8), ref(root))
}

func (b *program) emitAndroidInsetsListener() {
	listener := b.d.addClass(runeInsetsListener, objectDesc)
	listener.interfaces = []string{insetsListener}
	ctor := b.androidMethod(listener, "<init>", "V", 0x10001, false)
	ctor.call(invokeDirect, objectDesc, "<init>", "V", nil, ref(8))
	ctor.ret("V", 0)
	ctor.finish()

	// WindowInsets.Type and getInsets are available from API 30. Keep
	// references to them in the listener instantiated on the modern path.
	const insetType = "Landroid/view/WindowInsets$Type;"
	const sides = "Landroid/graphics/Insets;"
	apply := b.androidMethod(listener, "onApplyWindowInsets", insetsDesc, 0x0001, true, viewDesc, insetsDesc)
	bars := apply.call(invokeStatic, insetType, "systemBars", "I", nil)
	cutout := apply.call(invokeStatic, insetType, "displayCutout", "I", nil)
	ime := apply.call(invokeStatic, insetType, "ime", "I", nil)
	mask := apply.intBinary(0x96, apply.intBinary(0x96, bars, cutout), ime)
	insets := apply.call(invokeVirtual, insetsDesc, "getInsets", sides, []string{"I"}, ref(10), word(mask))
	padding := []operand{ref(9)}
	apply.move(4, ref(insets))
	for _, side := range []string{"left", "top", "right", "bottom"} {
		f := b.d.field(sides, side, "I")
		apply.emit(0x4052) // iget v0, v4
		apply.index(&f.symbol, false)
		value := apply.take(1)
		apply.move(value, word(0))
		padding = append(padding, word(value))
	}
	apply.call(invokeVirtual, viewDesc, "setPadding", "V", []string{"I", "I", "I", "I"}, padding...)
	apply.ret(insetsDesc, 10)
	apply.finish()
}

func (c *compiler) androidSystemBars(color, lightIcons register) {
	const windowDesc = "Landroid/view/Window;"
	window := c.call(invokeVirtual, activityDesc, "getWindow", windowDesc, nil, ref(c.staticGet(c.b.android.activity)))
	decor := c.call(invokeVirtual, windowDesc, "getDecorView", viewDesc, nil, ref(window))
	tint := c.intValue(color)
	root := c.staticGet(c.b.androidContentField())
	noRoot := &label{}
	c.ifZero(0x38, root, noRoot)
	c.call(invokeVirtual, viewDesc, "setBackgroundColor", "V", []string{"I"}, ref(root), word(tint))
	c.mark(noRoot)
	c.call(invokeVirtual, windowDesc, "setStatusBarColor", "V", []string{"I"}, ref(window), word(tint))
	c.call(invokeVirtual, windowDesc, "setNavigationBarColor", "V", []string{"I"}, ref(window), word(tint))
	flags := c.call(invokeVirtual, viewDesc, "getSystemUiVisibility", "I", nil, ref(decor))
	mask := c.const32(0x2010) // LIGHT_STATUS_BAR | LIGHT_NAVIGATION_BAR
	updated := c.take(1)
	c.move(updated, word(c.intBinary(0x95, flags, c.const32(^int32(0x2010)))))
	apply := &label{}
	c.ifZero(0x39, c.androidBool(lightIcons), apply)
	c.move(updated, word(c.intBinary(0x96, updated, mask)))
	c.mark(apply)
	c.call(invokeVirtual, viewDesc, "setSystemUiVisibility", "V", []string{"I"}, ref(decor), word(updated))
}
