package dexgen

import (
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

const (
	httpReference = "Ljava/util/concurrent/atomic/AtomicReference;"
	httpRunnable  = "Lrunescript/generated/HttpRequest;"
	httpURL       = "Ljava/net/URL;"
	httpConn      = "Ljava/net/HttpURLConnection;"
	httpMap       = "Ljava/util/Map;"
	httpBodyLimit = 16 * 1024 * 1024
)

func (c *compiler) androidHTTPCall(n *ir.CallNative) register {
	if c.b.android == nil {
		unsupported(n.Site, "std:http requires build --target apk on Android")
	}
	args := make([]register, len(n.Args))
	for i, arg := range n.Args {
		args[i] = c.val(arg)
		c.nonnull(args[i])
	}
	c.pos(n.Site)
	switch n.Func.Name {
	case "get":
		return c.invoke(invokeStatic, c.b.androidHTTPMethod(), ref(c.string("GET")), ref(args[0]),
			ref(c.plainObject(listDesc)), ref(c.array(byteArray, c.const32(0))))
	case "request", "start":
		var body register
		if n.Args[3].Type() == types.StringT {
			body = c.utf8(args[3])
		} else {
			body = c.rawBytes(args[3], "http.request")
		}
		if n.Func.Name == "request" {
			return c.invoke(invokeStatic, c.b.androidHTTPMethod(), ref(args[0]), ref(args[1]), ref(args[2]), ref(body))
		}
		f := c.b.androidHTTPWorker()
		pending := c.plainObject(httpReference)
		worker := c.new(httpRunnable)
		c.invoke(invokeDirect, f, ref(worker), ref(pending), ref(args[0]), ref(args[1]), ref(args[2]), ref(body))
		const thread = "Ljava/lang/Thread;"
		t := c.new(thread)
		c.call(invokeDirect, thread, "<init>", "V", []string{runnableDesc}, ref(t), ref(worker))
		c.call(invokeVirtual, thread, "start", "V", nil, ref(t))
		return pending
	case "poll":
		value := c.cast(c.call(invokeVirtual, httpReference, "get", objectDesc, nil, ref(args[0])), objectArray)
		out := c.take(1)
		c.move(out, ref(c.const32(0)))
		done, success := &label{}, &label{}
		c.ifZero(0x38, value, done)
		failure := c.cast(c.arrayGet(value, c.const32(1), objectDesc), throwableDesc)
		c.ifZero(0x38, failure, success)
		c.throw(failure)
		c.mark(success)
		c.move(out, ref(c.cast(c.arrayGet(value, c.const32(0), objectDesc), objectArray)))
		c.mark(done)
		return out
	case "status":
		return c.cast(c.arrayGet(args[0], c.const32(0), objectDesc), requireDesc(types.Int, n.Site))
	case "header", "headerValues":
		list := c.androidHTTPHeaders(args[0], args[1])
		if n.Func.Name == "headerValues" {
			return list
		}
		out := c.take(1)
		c.move(out, ref(c.string("")))
		done := &label{}
		c.ifZero(0x38, c.listSize(list), done)
		c.move(out, ref(c.listGet(list, c.const32(0), types.StringT)))
		c.mark(done)
		return out
	case "body", "text":
		bytes := c.cast(c.arrayGet(args[0], c.const32(2), objectDesc), byteArray)
		if n.Func.Name == "body" {
			return c.boxedBytes(bytes, "http.body")
		}
		out := c.new(stringDesc)
		c.call(invokeDirect, stringDesc, "<init>", "V", []string{byteArray, stringDesc}, ref(out), ref(bytes), ref(c.string("UTF-8")))
		return out
	default:
		unsupported(n.Site, "std:http.%s has no Android implementation", n.Func.Name)
	}
	return 0
}

func (b *program) androidHTTPMethod() *methodRef {
	if b.android.httpRequest != nil {
		return b.android.httpRequest
	}
	c := b.androidMethod(b.class, "bufferedHttpRequest", objectArray, 0x0008, false, stringDesc, stringDesc, listDesc, byteArray)
	b.android.httpRequest = c.m.ref
	const looper = "Landroid/os/Looper;"
	current := c.call(invokeStatic, looper, "myLooper", looper, nil)
	main := c.call(invokeStatic, looper, "getMainLooper", looper, nil)
	background := &label{}
	c.ifPair(0x33, ref(current), ref(main), background)
	c.fault(types.ErrorT, 4, "use http.start and http.poll for requests from the Android UI thread")
	c.mark(background)

	start := c.pc()
	url := c.new(httpURL)
	c.call(invokeDirect, httpURL, "<init>", "V", []string{stringDesc}, ref(url), ref(9))
	scheme := c.call(invokeVirtual, httpURL, "getProtocol", stringDesc, nil, ref(url))
	host := c.call(invokeVirtual, httpURL, "getHost", stringDesc, nil, ref(url))
	validScheme, invalid, validated := &label{}, &label{}, &label{}
	for _, candidate := range []string{"https", "http"} {
		equal := c.call(invokeVirtual, stringDesc, "equals", "Z", []string{objectDesc}, ref(scheme), ref(c.string(candidate)))
		c.ifZero(0x39, equal, validScheme)
	}
	c.jump(invalid)
	c.mark(validScheme)
	c.ifZero(0x39, c.call(invokeVirtual, stringDesc, "length", "I", nil, ref(host)), validated)
	c.mark(invalid)
	c.fault(types.ArgumentErrorT, 4, "expected an absolute HTTP or HTTPS URL")
	c.mark(validated)
	conn := c.cast(c.call(invokeVirtual, httpURL, "openConnection", "Ljava/net/URLConnection;", nil, ref(url)), httpConn)
	response := c.array(objectArray, c.const32(3))
	c.finallyDo(func() {
		for _, method := range []string{"setConnectTimeout", "setReadTimeout"} {
			c.call(invokeVirtual, httpConn, method, "V", []string{"I"}, ref(conn), word(c.const32(30000)))
		}
		c.call(invokeVirtual, httpConn, "setRequestMethod", "V", []string{stringDesc}, ref(conn), ref(8))
		// The platform connection owns certificate validation and redirects.
		c.androidHTTPRequestHeaders(conn, 10)
		length := c.byteLen(11)
		empty := &label{}
		c.ifZero(0x38, length, empty)
		c.call(invokeVirtual, httpConn, "setDoOutput", "V", []string{"Z"}, ref(conn), word(c.const32(1)))
		out := c.call(invokeVirtual, httpConn, "getOutputStream", outputStream, nil, ref(conn))
		c.finallyDo(func() { c.streamWrite(out, 11) }, func() {
			c.call(invokeVirtual, outputStream, "close", "V", nil, ref(out))
		})
		c.mark(empty)
		status := c.call(invokeVirtual, httpConn, "getResponseCode", "I", nil, ref(conn))
		c.arrayPut(response, c.const32(0), c.boxInt(status))
		fields := c.call(invokeVirtual, httpConn, "getHeaderFields", httpMap, nil, ref(conn))
		c.arrayPut(response, c.const32(1), fields)
		data := c.array(byteArray, c.const32(0))
		in := c.take(1)
		success, read, complete := &label{}, &label{}, &label{}
		c.ifPair(0x34, word(status), word(c.const32(400)), success)
		c.move(in, ref(c.call(invokeVirtual, httpConn, "getErrorStream", inputStream, nil, ref(conn))))
		c.jump(read)
		c.mark(success)
		c.move(in, ref(c.call(invokeVirtual, httpConn, "getInputStream", inputStream, nil, ref(conn))))
		c.mark(read)
		c.ifZero(0x38, in, complete)
		c.finallyDo(func() {
			total := c.const32(0)
			body := c.readStream(in, total, func() {
				valid := &label{}
				c.ifPair(0x37, word(total), word(c.const32(httpBodyLimit)), valid)
				c.fault(types.RangeErrorT, 10, "HTTP response body exceeds 16 MiB")
				c.mark(valid)
			})
			c.move(data, ref(body))
		}, func() {
			c.call(invokeVirtual, inputStream, "close", "V", nil, ref(in))
		})
		c.mark(complete)
		c.arrayPut(response, c.const32(2), data)
	}, func() {
		c.call(invokeVirtual, httpConn, "disconnect", "V", nil, ref(conn))
	})
	end := c.pc()
	c.ret(objectArray, response)

	failed := &label{pc: c.pc(), bound: true}
	failure := c.take(1)
	c.emit(0x0d | uint16(failure)<<8)
	message := c.call(invokeVirtual, throwableDesc, "getMessage", stringDesc, nil, ref(failure))
	c.throw(c.newError(types.ErrorT, c.concat(c.string("http: "), c.objectString(message)), c.boxInt(c.const32(4))))
	c.protect(start, end, []catchLabel{{"Ljava/io/IOException;", failed}, {"Ljava/lang/IllegalArgumentException;", failed}})
	c.finishRegions()
	c.finish()
	return c.m.ref
}

func (c *compiler) androidHTTPRequestHeaders(conn, values register) {
	size := c.listSize(values)
	i := c.const32(0)
	loop, done, valid := &label{}, &label{}, &label{}
	c.mark(loop)
	c.ifPair(0x35, word(i), word(size), done)
	strings := types.NewArray(types.StringT)
	pair := c.listGet(values, i, strings)
	c.ifPair(0x32, word(c.listSize(pair)), word(c.const32(2)), valid)
	c.fault(types.ArgumentErrorT, 4, "each header must have a name and a value")
	c.mark(valid)
	key := c.listGet(pair, c.const32(0), types.StringT)
	value := c.listGet(pair, c.const32(1), types.StringT)
	c.call(invokeVirtual, httpConn, "addRequestProperty", "V", []string{stringDesc, stringDesc}, ref(conn), ref(key), ref(value))
	c.increment(i)
	c.jump(loop)
	c.mark(done)
}

func (c *compiler) androidHTTPHeaders(response, name register) register {
	fields := c.cast(c.arrayGet(response, c.const32(1), objectDesc), httpMap)
	entries := c.call(invokeInterface, httpMap, "entrySet", "Ljava/util/Set;", nil, ref(fields))
	const iterator = "Ljava/util/Iterator;"
	iter := c.call(invokeInterface, "Ljava/util/Set;", "iterator", iterator, nil, ref(entries))
	out := c.plainObject(listDesc)
	loop, done := &label{}, &label{}
	c.mark(loop)
	c.ifZero(0x38, c.call(invokeInterface, iterator, "hasNext", "Z", nil, ref(iter)), done)
	const entryDesc = "Ljava/util/Map$Entry;"
	entry := c.cast(c.call(invokeInterface, iterator, "next", objectDesc, nil, ref(iter)), entryDesc)
	key := c.cast(c.call(invokeInterface, entryDesc, "getKey", objectDesc, nil, ref(entry)), stringDesc)
	matches := c.call(invokeVirtual, stringDesc, "equalsIgnoreCase", "Z", []string{stringDesc}, ref(name), ref(key))
	c.ifZero(0x38, matches, loop)
	values := c.cast(c.call(invokeInterface, entryDesc, "getValue", objectDesc, nil, ref(entry)), "Ljava/util/Collection;")
	c.call(invokeVirtual, listDesc, "addAll", "Z", []string{"Ljava/util/Collection;"}, ref(out), ref(values))
	c.jump(loop)
	c.mark(done)
	return out
}

func (b *program) androidHTTPWorker() *methodRef {
	if b.android.httpInit != nil {
		return b.android.httpInit
	}
	request := b.androidHTTPMethod()
	worker := b.d.addClass(httpRunnable, objectDesc)
	worker.interfaces = []string{runnableDesc}
	parameters := []string{httpReference, stringDesc, stringDesc, listDesc, byteArray}
	fields := make([]*fieldRef, len(parameters))
	for i, name := range []string{"result", "method", "url", "headers", "body"} {
		fields[i] = b.d.field(httpRunnable, name, parameters[i])
		worker.fields = append(worker.fields, &field{fields[i], 0x0012})
	}
	c := b.androidMethod(worker, "<init>", "V", 0x10001, false, parameters...)
	b.android.httpInit = c.m.ref
	c.call(invokeDirect, objectDesc, "<init>", "V", nil, ref(8))
	for i, f := range fields {
		c.move(4, ref(register(i+9)))
		c.move(5, ref(8))
		c.emit(0x545b)
		c.index(&f.symbol, false)
	}
	c.ret("V", 0)
	c.finish()
	run := b.androidMethod(worker, "run", "V", 0x0001, true)
	out := run.array(objectArray, run.const32(2))
	target := run.httpWorkerField(fields[0])
	start := run.pc()
	var args []operand
	for _, f := range fields[1:] {
		args = append(args, ref(run.httpWorkerField(f)))
	}
	run.arrayPut(out, run.const32(0), run.invoke(invokeStatic, request, args...))
	end := run.pc()
	done := &label{}
	run.jump(done)
	failed := &label{pc: run.pc(), bound: true}
	err := run.take(1)
	run.emit(0x0d | uint16(err)<<8)
	run.arrayPut(out, run.const32(1), err)
	run.mark(done)
	run.call(invokeVirtual, httpReference, "set", "V", []string{objectDesc}, ref(target), ref(out))
	run.ret("V", 0)
	run.protect(start, end, []catchLabel{{throwableDesc, failed}})
	run.finishRegions()
	run.finish()
	return b.android.httpInit
}

func (c *compiler) httpWorkerField(field *fieldRef) register {
	c.move(5, ref(8))
	c.emit(0x5054)
	c.index(&field.symbol, false)
	out := c.take(1)
	c.move(out, ref(0))
	return out
}
