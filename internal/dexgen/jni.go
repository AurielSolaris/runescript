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
	params, result, prefix := []string{stringDesc}, stringDesc, "text"
	switch n.Func.Name {
	case "callLong":
		params, result, prefix = []string{"J", "J"}, "J", "long"
		for _, arg := range n.Args[1:] {
			value := c.val(arg)
			c.nonnull(value)
			args = append(args, wide(c.bigUnary("longValue", "J", value)))
		}
	case "callString":
		value := c.val(n.Args[1])
		c.nonnull(value)
		args = append(args, ref(value))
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
