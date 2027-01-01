package dexgen

import (
	"regexp"
	"slices"

	"github.com/AurielSolaris/runescript/internal/ir"
)

const (
	nativeAccess = 0x0100
	jniClass     = "Lrunescript/generated/JniBridge;"
	jniPrefix    = "Java_runescript_generated_JniBridge_"
)

var jniName = regexp.MustCompile("^[A-Za-z][A-Za-z0-9]{0,95}$")

func (c *compiler) jniCall(n *ir.CallNative) register {
	if c.b.android == nil {
		unsupported(n.Site, "rune:jni requires build --target apk")
	}
	name, literal := n.Args[0].(*ir.StringConst)
	if !literal || !jniName.MatchString(name.Value) {
		unsupported(n.Site, "rune:jni requires a literal symbol beginning with a letter and containing only ASCII letters and digits")
	}
	args := make([]operand, 0, len(n.Args)-1)
	var params []string
	var result, prefix string
	switch n.Func.Name {
	case "callLong":
		params, result, prefix = []string{"J", "J"}, "J", "long"
	case "callString":
		params, result, prefix = []string{stringDesc}, stringDesc, "text"
	case "callLongString":
		params, result, prefix = []string{"J", stringDesc}, "J", "handleText"
	case "callStringLong":
		params, result, prefix = []string{"J"}, stringDesc, "readHandle"
	}
	for i, param := range params {
		value := c.val(n.Args[i+1])
		c.nonnull(value)
		if param == "J" {
			args = append(args, wide(c.bigUnary("longValue", "J", value)))
		} else {
			args = append(args, ref(value))
		}
	}
	method := c.b.jniMethod(prefix+name.Value, result, params)
	c.pos(n.Site)
	out := c.invoke(invokeStatic, method, args...)
	if result == "J" {
		return c.boxLong(out)
	}
	return out
}

func (b *program) jniMethod(name, result string, params []string) *methodRef {
	if b.jniBridge == nil {
		b.jniMethods = map[string]*methodRef{}
		b.jniBridge = b.d.addClass(jniClass, objectDesc)
		init := b.androidMethod(b.jniBridge, "<clinit>", "V", 0x10008, false)
		init.call(invokeStatic, "Ljava/lang/System;", "loadLibrary", "V", []string{stringDesc}, ref(init.string("runescript_jni")))
		init.ret("V", 0)
		init.finish()
	}
	if ref := b.jniMethods[name]; ref != nil {
		return ref
	}
	ref := b.d.method(jniClass, name, result, params...)
	b.jniMethods[name] = ref
	b.jniBridge.methods = append(b.jniBridge.methods, &method{ref: ref, flags: nativeAccess | 0x0009})
	return ref
}

func (b *program) jniSymbols() []string {
	names := make([]string, 0, len(b.jniMethods))
	for name := range b.jniMethods {
		names = append(names, jniPrefix+name)
	}
	slices.Sort(names)
	return names
}
