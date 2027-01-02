package dexgen

import (
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
	"github.com/AurielSolaris/runescript/stdlib"
)

const (
	linearDesc       = "Landroid/widget/LinearLayout;"
	activityDesc     = "Landroid/app/Activity;"
	launcherDesc     = "Lrunescript/generated/RuneActivity;"
	viewDesc         = "Landroid/view/View;"
	groupDesc        = "Landroid/view/ViewGroup;"
	textViewDesc     = "Landroid/widget/TextView;"
	contextDesc      = "Landroid/content/Context;"
	bundleDesc       = "Landroid/os/Bundle;"
	listenerDesc     = "Lrunescript/generated/ClickListener;"
	watcherDesc      = "Lrunescript/generated/TextWatcher;"
	watcherInterface = "Landroid/text/TextWatcher;"
	clickInterface   = "Landroid/view/View$OnClickListener;"
	mapDesc          = "Ljava/util/HashMap;"
	preferencesDesc  = "Landroid/content/SharedPreferences;"
	editorDesc       = "Landroid/content/SharedPreferences$Editor;"
	charSequence     = "Ljava/lang/CharSequence;"
)

type androidProgram struct {
	activity, screen, routes, history *fieldRef
	show, back, click                 *methodRef
	input, updateKeyed, assetText     *methodRef
	loadFont                          *methodRef
	content, taskHandler              *fieldRef
	folderCallback                    *fieldRef
	documentFd, fsExists              *methodRef
	httpRequest, httpInit             *methodRef
	lifecycle                         map[string]*fieldRef
	usesInput, usesLifecycle          bool
	usesClicks, usesRoutes            bool
}

func (b *program) androidFields() *androidProgram {
	a := &androidProgram{
		activity:  b.d.field(programClass, "activity", activityDesc),
		screen:    b.d.field(programClass, "screen", stringDesc),
		routes:    b.d.field(programClass, "routes", mapDesc),
		history:   b.d.field(programClass, "history", listDesc),
		show:      b.d.method(programClass, "showRoute", "V", stringDesc, "Z"),
		back:      b.d.method(programClass, "goBack", "Z"),
		click:     b.d.method(programClass, "dispatchClick", "V", objectArray),
		input:     b.d.method(programClass, "dispatchInput", "V", objectArray, stringDesc),
		lifecycle: map[string]*fieldRef{},
	}
	for _, f := range []*fieldRef{a.activity, a.screen, a.routes, a.history} {
		b.class.fields = append(b.class.fields, &field{f, 0x0008})
	}
	return a
}

func (b *program) androidMethod(class *class, name, result string, flags uint32, virtual bool, params ...string) *compiler {
	m := &method{ref: b.d.method(class.name, name, result, params...), flags: flags, virtual: virtual}
	class.methods = append(class.methods, m)
	c := &compiler{b: b}
	args := params
	if flags&8 == 0 {
		args = append([]string{class.name}, params...)
	}
	slots := 0
	for _, desc := range args {
		slots++
		if kind(desc) == 'J' {
			slots++
		}
	}
	c.init(b.d, m, slots)
	offset := scratch
	for _, desc := range args {
		k := kind(desc)
		c.parameter(register(offset), k)
		offset++
		if k == 'J' {
			offset++
		}
	}
	return c
}

func (b *program) androidLauncher() {
	a := b.android
	activity := b.d.addClass(launcherDesc, activityDesc)
	if a.folderCallback != nil {
		b.androidFolderResult(activity)
	}
	if a.taskHandler != nil {
		activity.fields = append(activity.fields, &field{a.taskHandler, 0})
	}
	ctor := b.androidMethod(activity, "<init>", "V", 0x10001, false)
	ctor.call(invokeDirect, activityDesc, "<init>", "V", nil, ref(8))
	ctor.ret("V", 0)
	ctor.finish()

	create := b.androidMethod(activity, "onCreate", "V", 0x0004, true, bundleDesc)
	create.call(invokeSuper, activityDesc, "onCreate", "V", []string{bundleDesc}, ref(8), ref(9))
	create.staticSet(a.activity, 8)
	if a.taskHandler != nil {
		create.androidCreateTaskHandler()
	}
	if a.content != nil || a.usesRoutes {
		create.androidContent()
	}
	for _, field := range []*fieldRef{a.routes, a.history} {
		r := create.new(field.typ)
		create.call(invokeDirect, field.typ, "<init>", "V", nil, ref(r))
		create.staticSet(field, r)
	}
	create.staticSet(a.screen, create.const32(0))
	for _, name := range []string{"onResume", "onPause", "onDestroy"} {
		if f := a.lifecycle[name]; f != nil {
			create.staticSet(f, create.const32(0))
		}
	}
	create.invoke(invokeStatic, b.d.method(programClass, "main", "I"))
	if a.usesRoutes {
		done := &label{}
		create.ifZero(0x38, 9, done)
		saved := create.call(invokeVirtual, bundleDesc, "getString", stringDesc, []string{stringDesc}, ref(9), ref(create.string("runescript.route")))
		create.ifZero(0x38, saved, done)
		exists := create.call(invokeVirtual, mapDesc, "containsKey", "Z", []string{objectDesc}, ref(create.staticGet(a.routes)), ref(saved))
		create.ifZero(0x38, exists, done)
		history := create.call(invokeVirtual, bundleDesc, "getStringArrayList", listDesc, []string{stringDesc}, ref(9), ref(create.string("runescript.history")))
		noHistory := &label{}
		create.ifZero(0x38, history, noHistory)
		create.staticSet(a.history, history)
		create.mark(noHistory)
		create.invoke(invokeStatic, a.show, ref(saved), word(create.const32(0)))
		create.mark(done)
	}
	create.ret("V", 0)
	create.finish()

	destroy := b.androidMethod(activity, "onDestroy", "V", 0x0004, true)
	destroy.call(invokeSuper, activityDesc, "onDestroy", "V", nil, ref(8))
	other := &label{}
	destroy.ifPair(0x33, ref(8), ref(destroy.staticGet(a.activity)), other)
	destroy.androidLifecycle("onDestroy")
	if a.folderCallback != nil {
		destroy.staticSet(a.folderCallback, destroy.const32(0))
	}
	for _, name := range []string{"onResume", "onPause", "onDestroy"} {
		if f := a.lifecycle[name]; f != nil {
			destroy.staticSet(f, destroy.const32(0))
		}
	}
	for _, f := range []*fieldRef{a.activity, a.routes, a.history, a.screen} {
		destroy.staticSet(f, destroy.const32(0))
	}
	if a.content != nil {
		destroy.staticSet(a.content, destroy.const32(0))
	}
	destroy.mark(other)
	if a.taskHandler != nil {
		destroy.call(invokeVirtual, handlerDesc, "removeCallbacksAndMessages", "V", []string{objectDesc},
			ref(destroy.activityHandler(8)), ref(destroy.const32(0)))
	}
	destroy.ret("V", 0)
	destroy.finish()

	for _, name := range []string{"onResume", "onPause"} {
		if a.lifecycle[name] != nil {
			hook := b.androidMethod(activity, name, "V", 0x0004, true)
			hook.call(invokeSuper, activityDesc, name, "V", nil, ref(8))
			hook.androidLifecycle(name)
			hook.ret("V", 0)
			hook.finish()
		}
	}
	if a.usesRoutes {
		save := b.androidMethod(activity, "onSaveInstanceState", "V", 0x0004, true, bundleDesc)
		save.call(invokeSuper, activityDesc, "onSaveInstanceState", "V", []string{bundleDesc}, ref(8), ref(9))
		save.call(invokeVirtual, bundleDesc, "putString", "V", []string{stringDesc, stringDesc},
			ref(9), ref(save.string("runescript.route")), ref(save.staticGet(a.screen)))
		save.call(invokeVirtual, bundleDesc, "putStringArrayList", "V", []string{stringDesc, listDesc},
			ref(9), ref(save.string("runescript.history")), ref(save.staticGet(a.history)))
		save.ret("V", 0)
		save.finish()
		back := b.androidMethod(activity, "onBackPressed", "V", 0x0001, true)
		done := &label{}
		back.ifZero(0x39, back.invoke(invokeStatic, a.back), done)
		back.call(invokeSuper, activityDesc, "onBackPressed", "V", nil, ref(8))
		back.mark(done)
		back.ret("V", 0)
		back.finish()
		b.androidRouting()
	}
	if a.usesClicks || a.usesLifecycle || a.taskHandler != nil {
		b.androidVoidDispatch()
	}
	if a.usesClicks {
		b.androidClicks()
	}
	if a.usesInput {
		b.androidInput()
	}
	if a.taskHandler != nil {
		b.androidRunnable()
	}
}

func (c *compiler) androidLifecycle(name string) {
	f := c.b.android.lifecycle[name]
	if f == nil {
		return
	}
	e := c.staticGet(f)
	done := &label{}
	c.ifZero(0x38, e, done)
	c.invoke(invokeStatic, c.b.android.click, ref(e))
	c.mark(done)
}

func (b *program) androidClicks() {
	listener := b.d.addClass(listenerDesc, objectDesc)
	listener.interfaces = []string{clickInterface}
	fn := b.d.field(listenerDesc, "callback", objectArray)
	listener.fields = append(listener.fields, &field{fn, 0x0012})
	ctor := b.androidMethod(listener, "<init>", "V", 0x10000, false, objectArray)
	ctor.call(invokeDirect, objectDesc, "<init>", "V", nil, ref(8))
	ctor.move(4, ref(9))
	ctor.move(5, ref(8))
	ctor.emit(0x545b)
	ctor.index(&fn.symbol, false)
	ctor.ret("V", 0)
	ctor.finish()
	click := b.androidMethod(listener, "onClick", "V", 0x0001, true, viewDesc)
	click.move(5, ref(8))
	click.emit(0x5054)
	click.index(&fn.symbol, false)
	r := click.take(1)
	click.move(r, ref(0))
	click.invoke(invokeStatic, b.android.click, ref(r))
	click.ret("V", 0)
	click.finish()

}

func (b *program) androidVoidDispatch() {
	dispatch := b.androidMethod(b.class, "dispatchClick", "V", 0x0008, false, objectArray)
	dispatch.dispatchedValue(8, types.NewFunc(nil, types.VoidT), nil)
	dispatch.ret("V", 0)
	dispatch.finish()
}

func (b *program) androidInput() {
	watcher := b.d.addClass(watcherDesc, objectDesc)
	watcher.interfaces = []string{watcherInterface}
	fn := b.d.field(watcherDesc, "callback", objectArray)
	watcher.fields = append(watcher.fields, &field{fn, 0x0012})
	ctor := b.androidMethod(watcher, "<init>", "V", 0x10000, false, objectArray)
	ctor.call(invokeDirect, objectDesc, "<init>", "V", nil, ref(8))
	ctor.move(4, ref(9))
	ctor.move(5, ref(8))
	ctor.emit(0x545b)
	ctor.index(&fn.symbol, false)
	ctor.ret("V", 0)
	ctor.finish()
	before := b.androidMethod(watcher, "beforeTextChanged", "V", 0x0001, true, charSequence, "I", "I", "I")
	before.ret("V", 0)
	before.finish()
	after := b.androidMethod(watcher, "afterTextChanged", "V", 0x0001, true, "Landroid/text/Editable;")
	after.ret("V", 0)
	after.finish()
	event := b.androidMethod(watcher, "onTextChanged", "V", 0x0001, true, charSequence, "I", "I", "I")
	event.move(5, ref(8))
	event.emit(0x5054)
	event.index(&fn.symbol, false)
	r := event.take(1)
	event.move(r, ref(0))
	event.invoke(invokeStatic, b.android.input, ref(r), ref(event.objectString(9)))
	event.ret("V", 0)
	event.finish()
	dispatch := b.androidMethod(b.class, "dispatchInput", "V", 0x0008, false, objectArray, stringDesc)
	dispatch.dispatchedValue(8, types.NewFunc([]*types.Type{types.StringT}, types.VoidT), []operand{ref(9)})
	dispatch.ret("V", 0)
	dispatch.finish()
}

func (b *program) androidRouting() {
	a := b.android
	m := &method{ref: a.show, flags: 0x0008}
	b.class.methods = append(b.class.methods, m)
	show := compiler{b: b}
	show.init(b.d, m, 2)
	show.parameter(8, 'L')
	show.parameter(9, 'I')
	fn := show.cast(show.call(invokeVirtual, mapDesc, "get", objectDesc, []string{objectDesc},
		ref(show.staticGet(a.routes)), ref(8)), objectArray)
	found := &label{}
	show.ifZero(0x39, fn, found)
	show.fault(types.ArgumentErrorT, 4, "android.navigate: unknown route")
	show.mark(found)
	view := show.dispatchedValue(fn, types.NewFunc(nil, stdlib.AndroidView), nil)
	show.nonnull(view)
	previous := show.staticGet(a.screen)
	noPush := &label{}
	show.ifZero(0x38, 9, noPush)
	show.ifZero(0x38, previous, noPush)
	show.listAdd(show.staticGet(a.history), previous)
	show.mark(noPush)
	show.mount(view)
	show.staticSet(a.screen, 8)
	show.ret("V", 0)
	show.finish()

	back := b.androidMethod(b.class, "goBack", "Z", 0x0008, false)
	history := back.staticGet(a.history)
	size := back.listSize(history)
	nonempty := &label{}
	back.ifZero(0x39, size, nonempty)
	back.ret("Z", back.const32(0))
	back.mark(nonempty)
	i := back.take(1)
	back.emit(0xd8|uint16(i)<<8, uint16(size)|0xff00)
	route := back.listRemove(history, i, types.StringT)
	back.invoke(invokeStatic, a.show, ref(route), word(back.const32(0)))
	back.ret("Z", back.const32(1))
	back.finish()
}
func (c *compiler) mount(view register) {
	c.nonnull(view)
	container := c.staticGet(c.b.androidContentField())
	c.call(invokeVirtual, groupDesc, "removeAllViews", "V", nil, ref(container))
	c.call(invokeVirtual, groupDesc, "addView", "V", []string{viewDesc}, ref(container), ref(view))
}
func (c *compiler) androidWidget(t string) register {
	view := c.new(t)
	c.call(invokeDirect, t, "<init>", "V", []string{contextDesc}, ref(view), ref(c.staticGet(c.b.android.activity)))
	return view
}
func (c *compiler) androidContainer(name string, children register) register {
	t := linearDesc
	if name == "box" {
		t = "Landroid/widget/FrameLayout;"
	}
	view := c.androidWidget(t)
	if name != "box" {
		orientation := int32(0)
		if name == "column" {
			orientation = 1
		}
		c.call(invokeVirtual, t, "setOrientation", "V", []string{"I"}, ref(view), word(c.const32(orientation)))
	}
	i, size := c.const32(0), c.listSize(children)
	loop, end := &label{}, &label{}
	c.mark(loop)
	c.ifPair(0x35, word(i), word(size), end)
	child := c.listGet(children, i, stdlib.AndroidView)
	c.nonnull(child)
	c.call(invokeVirtual, groupDesc, "addView", "V", []string{viewDesc}, ref(view), ref(child))
	c.increment(i)
	c.jump(loop)
	c.mark(end)
	return view
}
func (c *compiler) androidPrefs() register {
	return c.call(invokeVirtual, activityDesc, "getSharedPreferences", preferencesDesc, []string{stringDesc, "I"},
		ref(c.staticGet(c.b.android.activity)), ref(c.string("runescript")), word(c.const32(0)))
}
func (c *compiler) androidEdit(name string, args []register) {
	editor := c.call(invokeInterface, preferencesDesc, "edit", editorDesc, nil, ref(c.androidPrefs()))
	if name == "put" {
		c.call(invokeInterface, editorDesc, "putString", editorDesc, []string{stringDesc, stringDesc}, ref(editor), ref(args[0]), ref(args[1]))
	} else {
		c.call(invokeInterface, editorDesc, "remove", editorDesc, []string{stringDesc}, ref(editor), ref(args[0]))
	}
	ok := &label{}
	c.ifZero(0x39, c.call(invokeInterface, editorDesc, "commit", "Z", nil, ref(editor)), ok)
	c.fault(types.ErrorT, 4, "android storage write failed")
	c.mark(ok)
}
func (c *compiler) androidTextView(view register) register {
	ok := &label{}
	c.move(7, ref(view))
	c.emit(0x7020)
	c.index(c.d.typ(textViewDesc), false) // instance-of v0, v7
	c.ifZero(0x39, 0, ok)
	c.fault(types.TypeErrorT, 13, "android operation requires a text view")
	c.mark(ok)
	copy := c.take(1)
	c.move(copy, ref(view))
	return c.cast(copy, textViewDesc)
}
func (c *compiler) androidCall(n *ir.CallNative) register {
	a := c.b.android
	if a == nil {
		unsupported(n.Site, "rune:android requires build --target apk")
	}
	args := make([]register, len(n.Args))
	for i, v := range n.Args {
		args[i] = c.val(v)
	}
	at := func(i int) operand { return ref(args[i]) }
	c.pos(n.Site)
	switch name := n.Func.Name; name {
	case "column", "row", "box":
		return c.androidContainer(name, args[0])
	case "scroll":
		view := c.androidWidget("Landroid/widget/ScrollView;")
		c.nonnull(args[0])
		c.call(invokeVirtual, groupDesc, "addView", "V", []string{viewDesc}, ref(view), at(0))
		return view
	case "scrollEnd":
		c.androidScrollEnd(args[0])
	case "fillHeight", "fillWidth", "weightWidth", "wrapWidth":
		c.nonnull(args[0])
		const layoutParams = "Landroid/widget/LinearLayout$LayoutParams;"
		params := c.new(layoutParams)
		width, height, weight := int32(-1), int32(0), int32(0x3f800000)
		if name == "fillWidth" {
			height, weight = -2, 0
		} else if name == "weightWidth" {
			width, height = 0, -2
		} else if name == "wrapWidth" {
			width, height, weight = -2, -2, 0
		}
		c.call(invokeDirect, layoutParams, "<init>", "V", []string{"I", "I", "F"},
			ref(params), word(c.const32(width)), word(c.const32(height)), word(c.const32(weight)))
		c.call(invokeVirtual, viewDesc, "setLayoutParams", "V", []string{"Landroid/view/ViewGroup$LayoutParams;"},
			at(0), ref(params))
		return args[0]
	case "keyedColumn":
		view := c.androidWidget(linearDesc)
		c.call(invokeVirtual, linearDesc, "setOrientation", "V", []string{"I"}, ref(view), word(c.const32(1)))
		c.call(invokeVirtual, viewDesc, "setTag", "V", []string{objectDesc}, ref(view), ref(c.plainObject(mapDesc)))
		c.invoke(invokeStatic, c.b.androidKeyedMethod(), ref(view), at(0), at(1))
		return view
	case "updateKeyedColumn":
		c.invoke(invokeStatic, c.b.androidKeyedMethod(), at(0), at(1), at(2))
	case "assetText":
		return c.invoke(invokeStatic, c.b.androidAssetMethod(), at(0))
	case "resourceString":
		return c.androidResourceString(args[0], args[1])
	case "sdkVersion":
		return c.boxInt(c.androidSDK())
	case "text", "button", "textField":
		t := map[string]string{"text": textViewDesc, "button": "Landroid/widget/Button;", "textField": "Landroid/widget/EditText;"}[name]
		view := c.androidWidget(t)
		c.call(invokeVirtual, textViewDesc, "setText", "V", []string{charSequence}, ref(view), at(0))
		if name == "button" {
			c.androidClick(view, args[1])
		}
		return view
	case "writeText":
		c.call(invokeVirtual, textViewDesc, "setText", "V", []string{charSequence}, ref(c.androidTextView(args[0])), at(1))
	case "readText":
		return c.objectString(c.call(invokeVirtual, textViewDesc, "getText", charSequence, nil, ref(c.androidTextView(args[0]))))
	case "hint":
		c.call(invokeVirtual, textViewDesc, "setHint", "V", []string{charSequence}, ref(c.androidTextView(args[0])), at(1))
		return args[0]
	case "imageResource":
		return c.androidImage(args[0], args[1], args[2])
	case "onInput":
		a.usesInput = true
		view := c.androidTextView(args[0])
		handle := c.new(watcherDesc)
		c.call(invokeDirect, watcherDesc, "<init>", "V", []string{objectArray}, ref(handle), at(1))
		c.call(invokeVirtual, textViewDesc, "addTextChangedListener", "V", []string{watcherInterface}, ref(view), ref(handle))
		return args[0]
	case "onResume", "onPause", "onDestroy":
		a.usesLifecycle = true
		f := a.lifecycle[name]
		if f == nil {
			f = c.d.field(programClass, name+"Callback", objectArray)
			a.lifecycle[name] = f
			c.b.class.fields = append(c.b.class.fields, &field{f, 0x0008})
		}
		c.staticSet(f, args[0])
	case "render":
		c.mount(args[0])
	case "route":
		a.usesRoutes = true
		c.call(invokeVirtual, mapDesc, "put", objectDesc, []string{objectDesc, objectDesc}, ref(c.staticGet(a.routes)), at(0), at(1))
	case "navigate":
		a.usesRoutes = true
		c.invoke(invokeStatic, a.show, at(0), word(c.const32(1)))
	case "back":
		a.usesRoutes = true
		return c.boxBool(c.invoke(invokeStatic, a.back))
	case "currentRoute":
		return c.staticGet(a.screen)
	case "refresh":
		a.usesRoutes = true
		route := c.staticGet(a.screen)
		done := &label{}
		c.ifZero(0x38, route, done)
		c.invoke(invokeStatic, a.show, ref(route), word(c.const32(0)))
		c.mark(done)
	case "root":
		a.usesRoutes = true
		c.call(invokeVirtual, listDesc, "clear", "V", nil, ref(c.staticGet(a.history)))
		c.invoke(invokeStatic, a.show, at(0), word(c.const32(0)))
	case "copyText":
		c.androidCopyText(args[0])
	case "pickFolder":
		c.androidPickFolder(args[0])
	case "openDocumentFd":
		return c.boxInt(c.invoke(invokeStatic, c.b.androidDocumentFdMethod(), at(0), at(1)))
	case "closeDocumentFd":
		fd := c.call(invokeStatic, parcelFdDesc, "adoptFd", parcelFdDesc, []string{"I"}, word(c.intValue(args[0])))
		c.call(invokeVirtual, parcelFdDesc, "close", "V", nil, ref(fd))
	case "get":
		return c.call(invokeInterface, preferencesDesc, "getString", stringDesc, []string{stringDesc, stringDesc}, ref(c.androidPrefs()), at(0), at(1))
	case "put", "remove":
		c.androidEdit(name, args)
	case "filesDir":
		dir := c.call(invokeVirtual, contextDesc, "getFilesDir", fileDesc, nil, ref(c.staticGet(a.activity)))
		return c.call(invokeVirtual, fileDesc, "getAbsolutePath", stringDesc, nil, ref(dir))
	case "after":
		return c.androidAfter(args[0], args[1])
	case "cancelTask":
		c.nonnull(args[0])
		c.call(invokeVirtual, handlerDesc, "removeCallbacks", "V", []string{runnableDesc},
			ref(c.androidTaskHandler()), at(0))
	case "log":
		c.call(invokeStatic, "Landroid/util/Log;", "i", "I", []string{stringDesc, stringDesc}, ref(c.string("RuneScript")), at(0))
	case "finish":
		c.call(invokeVirtual, activityDesc, "finish", "V", nil, ref(c.staticGet(a.activity)))
	case "background":
		c.call(invokeVirtual, viewDesc, "setBackgroundColor", "V", []string{"I"}, at(0), word(c.intValue(args[1])))
		return args[0]
	case "gradientBackground":
		c.androidGradient(args[0], args[1], args[2])
		return args[0]
	case "roundedBackground":
		c.androidRounded(args[0], args[1], args[2], args[3])
		return args[0]
	case "foreground":
		c.call(invokeVirtual, textViewDesc, "setTextColor", "V", []string{"I"}, ref(c.androidTextView(args[0])), word(c.intValue(args[1])))
		return args[0]
	case "fontSize":
		f := c.take(1)
		c.move(4, word(c.intValue(args[1])))
		c.emit(0x4082)
		c.move(f, word(0))
		c.call(invokeVirtual, textViewDesc, "setTextSize", "V", []string{"F"}, ref(c.androidTextView(args[0])), word(f))
		return args[0]
	case "loadFont":
		return c.invoke(invokeStatic, c.b.androidFontMethod(), at(0))
	case "font":
		c.nonnull(args[1])
		c.call(invokeVirtual, textViewDesc, "setTypeface", "V", []string{typefaceDesc}, ref(c.androidTextView(args[0])), at(1))
		return args[0]
	case "padding", "paddingEdges":
		padding := []operand{at(0)}
		if name == "padding" {
			px := word(c.androidPixelInt(args[1]))
			padding = append(padding, px, px, px, px)
		} else {
			for _, edge := range args[1:] {
				padding = append(padding, word(c.androidPixelInt(edge)))
			}
		}
		c.call(invokeVirtual, viewDesc, "setPadding", "V", []string{"I", "I", "I", "I"}, padding...)
		return args[0]
	case "minSize":
		c.call(invokeVirtual, viewDesc, "setMinimumWidth", "V", []string{"I"}, at(0), word(c.androidPixelInt(args[1])))
		c.call(invokeVirtual, viewDesc, "setMinimumHeight", "V", []string{"I"}, at(0), word(c.androidPixelInt(args[2])))
		return args[0]
	case "maxTextWidth":
		c.call(invokeVirtual, textViewDesc, "setMaxWidth", "V", []string{"I"}, ref(c.androidTextView(args[0])), word(c.androidPixelInt(args[1])))
		return args[0]
	case "hintColor":
		c.call(invokeVirtual, textViewDesc, "setHintTextColor", "V", []string{"I"}, ref(c.androidTextView(args[0])), word(c.intValue(args[1])))
		return args[0]
	case "allCaps":
		c.call(invokeVirtual, textViewDesc, "setAllCaps", "V", []string{"Z"}, ref(c.androidTextView(args[0])), word(c.androidBool(args[1])))
		return args[0]
	case "onClick":
		c.call(invokeVirtual, viewDesc, "setContentDescription", "V", []string{charSequence}, at(0), at(1))
		c.androidClick(args[0], args[2])
		return args[0]
	case "gravity":
		c.androidGravity(args[0], args[1])
		return args[0]
	case "visible":
		visibility := c.const32(0)
		show := &label{}
		c.ifZero(0x39, c.androidBool(args[1]), show)
		c.move(visibility, word(c.const32(8)))
		c.mark(show)
		c.call(invokeVirtual, viewDesc, "setVisibility", "V", []string{"I"}, at(0), word(visibility))
	case "systemBars":
		c.androidSystemBars(args[0], args[1])
	default:
		unsupported(n.Site, "unknown Android operation %s", name)
	}
	return 0
}
