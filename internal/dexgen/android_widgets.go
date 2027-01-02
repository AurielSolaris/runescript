package dexgen

import "github.com/AurielSolaris/runescript/internal/types"

const drawableDesc = "Landroid/graphics/drawable/Drawable;"

func (c *compiler) androidPixels(dp register) register {
	res := c.call(invokeVirtual, activityDesc, "getResources", androidResDesc, nil, ref(c.staticGet(c.b.android.activity)))
	const metricsDesc = "Landroid/util/DisplayMetrics;"
	metrics := c.call(invokeVirtual, androidResDesc, "getDisplayMetrics", metricsDesc, nil, ref(res))
	density := c.d.field(metricsDesc, "density", "F")
	c.move(5, ref(metrics))
	c.emit(0x5052)
	c.index(&density.symbol, false)
	d := c.take(1)
	c.move(d, word(0))
	c.move(4, word(c.intValue(dp)))
	c.emit(0x4082) // int-to-float v0, v4
	value := c.take(1)
	c.move(value, word(0))
	c.move(5, word(d))
	c.move(4, word(value))
	c.emit(0x00a8, 0x0504) // mul-float v0, v4, v5
	c.move(value, word(0))
	return value
}

func (c *compiler) androidRounded(view, fill, stroke, radius register) {
	const gradient = "Landroid/graphics/drawable/GradientDrawable;"
	background := c.plainObject(gradient)
	c.call(invokeVirtual, gradient, "setColor", "V", []string{"I"}, ref(background), word(c.intValue(fill)))
	c.call(invokeVirtual, gradient, "setCornerRadius", "V", []string{"F"}, ref(background), word(c.androidPixels(radius)))
	ifNoStroke := &label{}
	rim := c.intValue(stroke)
	c.ifZero(0x38, rim, ifNoStroke)
	one := c.androidPixels(c.boxInt(c.const32(1)))
	width := c.call(invokeStatic, "Ljava/lang/Math;", "round", "I", []string{"F"}, word(one))
	c.call(invokeVirtual, gradient, "setStroke", "V", []string{"I", "I"}, ref(background), word(width), word(rim))
	c.mark(ifNoStroke)
	c.call(invokeVirtual, viewDesc, "setBackground", "V", []string{drawableDesc}, ref(view), ref(background))
}

func (c *compiler) androidImage(name, description, size register) register {
	const imageDesc = "Landroid/widget/ImageView;"
	view := c.androidWidget(imageDesc)
	activity := c.staticGet(c.b.android.activity)
	pkg := c.call(invokeVirtual, contextDesc, "getPackageName", stringDesc, nil, ref(activity))
	res := c.call(invokeVirtual, contextDesc, "getResources", androidResDesc, nil, ref(activity))
	id := c.call(invokeVirtual, androidResDesc, "getIdentifier", "I", []string{stringDesc, stringDesc, stringDesc},
		ref(res), ref(name), ref(c.string("drawable")), ref(pkg))
	c.call(invokeVirtual, imageDesc, "setImageResource", "V", []string{"I"}, ref(view), word(id))
	c.call(invokeVirtual, viewDesc, "setContentDescription", "V", []string{charSequence}, ref(view), ref(description))
	px := c.call(invokeStatic, "Ljava/lang/Math;", "round", "I", []string{"F"}, word(c.androidPixels(size)))
	const layout = "Landroid/widget/LinearLayout$LayoutParams;"
	params := c.new(layout)
	c.call(invokeDirect, layout, "<init>", "V", []string{"I", "I"}, ref(params), word(px), word(px))
	c.call(invokeVirtual, viewDesc, "setLayoutParams", "V", []string{"Landroid/view/ViewGroup$LayoutParams;"}, ref(view), ref(params))
	return view
}

func (c *compiler) androidCopyText(value register) {
	const managerDesc = "Landroid/content/ClipboardManager;"
	const clipDesc = "Landroid/content/ClipData;"
	service := c.call(invokeVirtual, contextDesc, "getSystemService", objectDesc, []string{stringDesc},
		ref(c.staticGet(c.b.android.activity)), ref(c.string("clipboard")))
	manager := c.cast(service, managerDesc)
	clip := c.call(invokeStatic, clipDesc, "newPlainText", clipDesc, []string{charSequence, charSequence},
		ref(c.string("")), ref(value))
	c.call(invokeVirtual, managerDesc, "setPrimaryClip", "V", []string{clipDesc}, ref(manager), ref(clip))
}

func (c *compiler) androidScrollEnd(view register) {
	const scrollDesc = "Landroid/widget/ScrollView;"
	valid, done := &label{}, &label{}
	c.move(7, ref(view))
	c.emit(0x7020)
	c.index(c.d.typ(scrollDesc), false)
	c.ifZero(0x39, 0, valid)
	c.fault(types.TypeErrorT, 13, "android.scrollEnd requires a scroll view")
	c.mark(valid)
	check := c.take(1)
	c.move(check, ref(view))
	scroll := c.cast(check, scrollDesc)
	child := c.call(invokeVirtual, groupDesc, "getChildAt", viewDesc, []string{"I"}, ref(scroll), word(c.const32(0)))
	c.ifZero(0x38, child, done)
	end := c.call(invokeVirtual, viewDesc, "getBottom", "I", nil, ref(child))
	c.call(invokeVirtual, scrollDesc, "smoothScrollTo", "V", []string{"I", "I"},
		ref(scroll), word(c.const32(0)), word(end))
	c.mark(done)
}

func (c *compiler) androidPixelInt(dp register) register {
	return c.call(invokeStatic, "Ljava/lang/Math;", "round", "I", []string{"F"}, word(c.androidPixels(dp)))
}

func (c *compiler) androidBool(value register) register {
	c.nonnull(value)
	return c.call(invokeVirtual, boolDesc, "booleanValue", "Z", nil, ref(value))
}

func (c *compiler) androidClick(view, callback register) {
	c.b.android.usesClicks = true
	c.nonnull(callback)
	handle := c.new(listenerDesc)
	c.call(invokeDirect, listenerDesc, "<init>", "V", []string{objectArray}, ref(handle), ref(callback))
	c.call(invokeVirtual, viewDesc, "setOnClickListener", "V", []string{clickInterface}, ref(view), ref(handle))
}

func (c *compiler) androidGravity(view, gravity register) {
	text, done := &label{}, &label{}
	c.move(7, ref(view))
	c.emit(0x7020) // instance-of v0, v7
	c.index(c.d.typ(linearDesc), false)
	c.ifZero(0x38, 0, text)
	container := c.take(1)
	c.move(container, ref(view))
	c.call(invokeVirtual, linearDesc, "setGravity", "V", []string{"I"}, ref(c.cast(container, linearDesc)), word(c.intValue(gravity)))
	c.jump(done)
	c.mark(text)
	c.call(invokeVirtual, textViewDesc, "setGravity", "V", []string{"I"}, ref(c.androidTextView(view)), word(c.intValue(gravity)))
	c.mark(done)
}

func (c *compiler) androidGradient(view, top, bottom register) {
	const gradient = "Landroid/graphics/drawable/GradientDrawable;"
	const orientation = "Landroid/graphics/drawable/GradientDrawable$Orientation;"
	colors := c.array("[I", c.const32(2))
	for i, color := range []register{top, bottom} {
		value := c.intValue(color)
		index := c.const32(int32(i))
		c.emit(0x4b|uint16(value)<<8, uint16(colors)|uint16(index)<<8) // aput
	}
	order := c.staticGet(c.d.field(orientation, "TOP_BOTTOM", orientation))
	drawable := c.new(gradient)
	c.call(invokeDirect, gradient, "<init>", "V", []string{orientation, "[I"}, ref(drawable), ref(order), ref(colors))
	c.call(invokeVirtual, viewDesc, "setBackground", "V", []string{drawableDesc}, ref(view), ref(drawable))
}
