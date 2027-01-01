package dexgen

import "github.com/AurielSolaris/runescript/internal/types"

const (
	handlerDesc      = "Landroid/os/Handler;"
	looperDesc       = "Landroid/os/Looper;"
	runnableDesc     = "Ljava/lang/Runnable;"
	runeRunnableDesc = "Lrunescript/generated/ActivityTask;"
)

func (c *compiler) androidTaskHandler() register {
	a := c.b.android
	if a.taskHandler == nil {
		a.taskHandler = c.d.field(launcherDesc, "taskHandler", handlerDesc)
	}
	owner := c.cast(c.staticGet(a.activity), launcherDesc)
	return c.activityHandler(owner)
}

func (c *compiler) activityHandler(owner register) register {
	c.move(5, ref(owner))
	c.emit(0x5054) // iget-object v0, v5
	c.index(&c.b.android.taskHandler.symbol, false)
	handler := c.take(1)
	c.move(handler, ref(0))
	return handler
}

func (c *compiler) androidCreateTaskHandler() {
	loop := c.call(invokeStatic, looperDesc, "getMainLooper", looperDesc, nil)
	handler := c.new(handlerDesc)
	c.call(invokeDirect, handlerDesc, "<init>", "V", []string{looperDesc}, ref(handler), ref(loop))
	c.move(4, ref(handler))
	c.move(5, ref(8))
	c.emit(0x545b) // iput-object v4, v5
	c.index(&c.b.android.taskHandler.symbol, false)
}

func (c *compiler) androidAfter(ms, callback register) register {
	c.nonnull(ms)
	c.nonnull(callback)
	invalid, valid := &label{}, &label{}
	c.ifZero(0x3a, c.bigUnary("signum", "I", ms), invalid)
	// A bounded delay also leaves room for Android to add the current uptime.
	max := c.const32(31)
	c.ifPair(0x37, word(c.bigUnary("bitLength", "I", ms)), word(max), valid)
	c.mark(invalid)
	c.fault(types.ArgumentErrorT, 4, "android.after: delay must be between 0 and 2147483647 ms")
	c.mark(valid)
	delay := c.bigUnary("longValue", "J", ms)
	task := c.new(runeRunnableDesc)
	owner := c.staticGet(c.b.android.activity)
	c.call(invokeDirect, runeRunnableDesc, "<init>", "V", []string{objectArray, activityDesc}, ref(task), ref(callback), ref(owner))
	posted := c.call(invokeVirtual, handlerDesc, "postDelayed", "Z", []string{runnableDesc, "J"},
		ref(c.androidTaskHandler()), ref(task), wide(delay))
	ok := &label{}
	c.ifZero(0x39, posted, ok)
	c.fault(types.ErrorT, 4, "android.after: could not enqueue callback")
	c.mark(ok)
	return task
}

func (b *program) androidRunnable() {
	task := b.d.addClass(runeRunnableDesc, objectDesc)
	task.interfaces = []string{runnableDesc}
	callback := b.d.field(runeRunnableDesc, "callback", objectArray)
	owner := b.d.field(runeRunnableDesc, "owner", activityDesc)
	task.fields = append(task.fields, &field{callback, 0x0012}, &field{owner, 0x0012})
	ctor := b.androidMethod(task, "<init>", "V", 0x10000, false, objectArray, activityDesc)
	ctor.call(invokeDirect, objectDesc, "<init>", "V", nil, ref(8))
	ctor.move(4, ref(9))
	ctor.move(5, ref(8))
	ctor.emit(0x545b)
	ctor.index(&callback.symbol, false)
	ctor.move(4, ref(10))
	ctor.emit(0x545b)
	ctor.index(&owner.symbol, false)
	ctor.ret("V", 0)
	ctor.finish()

	run := b.androidMethod(task, "run", "V", 0x0001, true)
	run.move(5, ref(8))
	run.emit(0x5054)
	run.index(&owner.symbol, false)
	activity := run.take(1)
	run.move(activity, ref(0))
	done := &label{}
	run.ifPair(0x33, ref(activity), ref(run.staticGet(b.android.activity)), done)
	run.move(5, ref(8))
	run.emit(0x5054)
	run.index(&callback.symbol, false)
	run.invoke(invokeStatic, b.android.click, ref(0))
	run.mark(done)
	run.ret("V", 0)
	run.finish()
}
