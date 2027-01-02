// Package dexgen lowers typed RuneScript IR to ordinary DEX 035 methods.
package dexgen

import (
	"fmt"
	"math"
	"slices"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
	"github.com/AurielSolaris/runescript/stdlib"
)

const (
	bigDesc     = "Ljava/math/BigInteger;"
	boolDesc    = "Ljava/lang/Boolean;"
	floatDesc   = "Ljava/lang/Double;"
	stringDesc  = "Ljava/lang/String;"
	objectArray = "[Ljava/lang/Object;"
	listDesc    = "Ljava/util/ArrayList;"
	setDesc     = "Ljava/util/LinkedHashSet;"
	runeError   = "Lrunescript/generated/Error;"
)

type program struct {
	d              *dexFile
	class          *class
	funcs          []*ir.Func
	methods        map[*ir.Func]*methodRef
	ids            map[*ir.Func]int
	callables      []callable
	statics        map[*ir.Func]static
	spans          map[ir.Stmt]ir.Span
	errors         map[*types.Type]*methodRef
	errorID        *fieldRef
	floatFormats   map[*methodRef]bool
	android        *androidProgram
	archiveMethods map[string]*methodRef
	roomMethods    map[string]*methodRef
	jniBridge      *class
	jniMethods     map[string]*methodRef
}
type callable struct {
	function *ir.Func
	bound    bool
}
type static struct {
	state, value *fieldRef
	getter       *methodRef
}

func targetDiagnostic(site ir.Span, msg string) error {
	return diagnostics.New(diagnostics.TargetDEX, site, "DEX target: %s", msg)
}
func Emit(p *ir.Program) ([]byte, error) {
	images, err := emit(p, false, 0)
	if err != nil {
		return nil, err
	}
	return images.DEX[0], nil
}

type APKImage struct {
	DEX        [][]byte
	JNISymbols []string
	Internet   bool
}

func EmitAPK(p *ir.Program, poolLimit int) (APKImage, error) {
	return emit(p, true, poolLimit)
}

func emit(p *ir.Program, apk bool, poolLimit int) (data APKImage, err error) {
	if err = ir.Verify(p); err != nil {
		return APKImage{}, err
	}
	defer func() {
		if r := recover(); r != nil {
			switch r := r.(type) {
			case targetError:
				err = r.err
			case limitError:
				err = targetDiagnostic(p.EntrySite, string(r))
			default:
				panic(r)
			}
		}
	}()
	b := program{d: newDEX(), methods: map[*ir.Func]*methodRef{}, ids: map[*ir.Func]int{}, statics: map[*ir.Func]static{}, spans: p.Spans, errors: map[*types.Type]*methodRef{}}
	b.class = b.d.addClass(programClass, objectDesc)
	if apk {
		b.android = b.androidFields()
	}
	b.buildErrors()
	for _, f := range p.Funcs {
		b.addFunc(f)
	}
	for _, f := range b.funcs {
		b.compile(f)
	}
	for _, f := range b.funcs {
		if s, ok := b.statics[f]; ok {
			b.compileStatic(f, s)
		}
	}
	b.entry(p.Entry, p.EntrySite)
	if apk {
		b.androidLauncher()
		images, err := b.d.writeAPK(b.class, poolLimit)
		return APKImage{DEX: images, JNISymbols: b.jniSymbols(), Internet: b.android.httpRequest != nil}, err
	}
	image, err := b.d.write()
	if err != nil {
		return APKImage{}, err
	}
	return APKImage{DEX: [][]byte{image}}, nil
}
func desc(t *types.Type) string {
	switch t.Kind {
	case types.Void:
		return "V"
	case types.Signed, types.Unsigned, types.Char:
		return bigDesc
	case types.Bool:
		return boolDesc
	case types.Float:
		return floatDesc
	case types.String:
		return stringDesc
	case types.Array:
		return listDesc
	case types.Set:
		return setDesc
	case types.Struct, types.Class, types.Func:
		return objectArray
	case types.Error:
		return errorDesc(t)
	case types.Opaque:
		if t == stdlib.RoomDatabase {
			return databaseDesc
		}
		if t == stdlib.AndroidView {
			return viewDesc
		}
		if t == stdlib.AndroidTask {
			return runnableDesc
		}
		if t == stdlib.AndroidFont {
			return typefaceDesc
		}
		if t == stdlib.HTTPResponse {
			return objectArray
		}
		if t == stdlib.HTTPPending {
			return httpReference
		}
		if t == stdlib.ArchiveEntry {
			return objectArray
		}
	}
	return ""
}
func errorDesc(t *types.Type) string { return "Lrunescript/generated/" + t.Name + ";" }
func requireDesc(t *types.Type, site ir.Span) string {
	if d := desc(t); d != "" {
		return d
	}
	unsupported(site, "unsupported value type %s", t)
	return ""
}
func (b *program) addFunc(f *ir.Func) {
	if b.methods[f] != nil {
		return
	}
	if len(f.CBodies) != 0 {
		unsupported(f.Span, "inline C function %q", f.Name)
	}
	if len(f.Params) > scratch {
		unsupported(f.Span, "function %q takes more than eight arguments", f.Name)
	}
	i := len(b.funcs)
	b.funcs = append(b.funcs, f)
	b.ids[f] = i
	params := make([]string, len(f.Params))
	for i, p := range f.Params {
		params[i] = requireDesc(p.Type, f.Span)
	}
	b.methods[f] = b.d.method(programClass, fmt.Sprintf("rune$%05d", i), requireDesc(f.Type.Result, f.Span), params...)
	ir.Walk(f.Body, func(node any) ir.WalkAction {
		switch n := node.(type) {
		case *ir.FuncStmt:
			b.addFunc(n.Func)
		case *ir.CallFunc:
			b.addFunc(n.Func)
		case *ir.FuncRef:
			b.addCallable(n.Func, false)
		case *ir.Lambda:
			b.addCallable(n.Func, false)
		case *ir.BoundMethod:
			b.addCallable(n.Func, true)
		case *ir.StaticGet:
			b.addStatic(n.Init)
		case *ir.StaticSet:
			b.addStatic(n.Init)
		}
		return ir.WalkChildren
	})
}
func (b *program) addCallable(f *ir.Func, bound bool) {
	b.addFunc(f)
	v := callable{f, bound}
	if !slices.Contains(b.callables, v) {
		b.callables = append(b.callables, v)
	}
}
func (b *program) addStatic(f *ir.Func) {
	b.addFunc(f)
	if _, ok := b.statics[f]; ok {
		return
	}
	name := fmt.Sprintf("static$%05d", b.ids[f])
	t := requireDesc(f.Type.Result, f.Span)
	s := static{b.d.field(programClass, name+"$state", boolDesc), b.d.field(programClass, name, t), b.d.method(programClass, name+"$get", t)}
	b.statics[f] = s
	b.class.fields = append(b.class.fields, &field{s.state, 0x000a}, &field{s.value, 0x000a})
}

type compiler struct {
	assembler
	b            *program
	f            *ir.Func
	site         ir.Span
	loops        []loop
	constructors []exit
	cleanups     []*cleanup
	regions      []protected
	returnReg    register
	exceptions   map[*ir.Try]register
	present      map[*ir.Var]bool
	old          []register
}
type loop struct{ stop, next exit }
type exit struct {
	dest  *label
	depth int
}
type cleanup struct{ exits []cleanupExit }
type cleanupExit struct {
	at     *label
	target exit
}
type protected struct {
	begin, end int
	handlers   []catchLabel
}
type catchLabel struct {
	typ   string
	label *label
}

func (b *program) compile(f *ir.Func) {
	m := &method{ref: b.methods[f], flags: 0x000a}
	b.class.methods = append(b.class.methods, m)
	c := compiler{b: b, f: f, site: f.Span, returnReg: scratch + register(f.FrameSlots), exceptions: map[*ir.Try]register{}}
	defer func() {
		if r := recover(); r != nil {
			if lim, ok := r.(limitError); ok {
				unsupported(c.site, "%s", lim)
			}
			panic(r)
		}
	}()
	slots := f.FrameSlots + 1
	c.present = map[*ir.Var]bool{}
	ir.Walk(f.Body, func(node any) ir.WalkAction {
		switch s := node.(type) {
		case *ir.Try:
			if s.Finally != nil {
				c.exceptions[s] = scratch + register(slots)
				slots++
			}
		case *ir.Decl:
			c.present[s.Var] = producesValue(s.Init)
		case *ir.Assign:
			c.present[s.Var] = c.present[s.Var] && producesValue(s.Value)
		}
		return ir.WalkChildren
	})
	c.init(b.d, m, slots)
	for _, p := range f.Params {
		c.parameter(c.slot(p), 'L')
	}
	if !c.stmt(f.Body) {
		if m.ref.proto.result == "V" {
			c.ret("V", 0)
		} else {
			c.unreachable()
		}
	}
	c.finishRegions()
	c.finish()
}

// A local may skip a null check only if its initializer and every store
// are known to produce present values on normal completion. We deliberately
// leave arbitrary calls and loads out of this proof.
func producesValue(e ir.Expr) bool {
	switch e.(type) {
	case *ir.IntConst, *ir.FloatConst, *ir.BoolConst, *ir.CharConst, *ir.StringConst,
		*ir.RequireValue, *ir.Arith, *ir.Bits, *ir.Complement, *ir.Shift, *ir.Neg,
		*ir.ArrayLit, *ir.SetLit, *ir.ObjectNew, *ir.StructLit, *ir.NewError,
		*ir.IsNull, *ir.Compare, *ir.Logic, *ir.Not, *ir.Concat, *ir.FuncRef, *ir.Lambda, *ir.BoundMethod:
		return true
	}
	return false
}

func (b *program) entry(f *ir.Func, site ir.Span) {
	if b.methods[f] == nil {
		unsupported(site, "missing entry function")
	}
	m := &method{ref: b.d.method(programClass, "main", "I"), flags: 0x0009}
	b.class.methods = append(b.class.methods, m)
	c := compiler{b: b, f: f, site: site}
	c.init(b.d, m, 0)
	c.pos(site)
	v := c.invoke(invokeStatic, b.methods[f])
	c.nonnull(v)
	c.ret("I", c.intValue(v))
	c.finish()
}
func (c *compiler) slot(v *ir.Var) register { return scratch + register(v.Slot) }

func (c *compiler) stmt(s ir.Stmt) bool {
	if s == nil {
		return false
	}
	previous := c.site
	if p, ok := c.b.spans[s]; ok {
		c.site = p
	}
	defer func() { c.site = previous }()
	c.reset()
	switch n := s.(type) {
	case *ir.Block:
		if n == nil {
			return false
		}
		for _, child := range n.Stmts {
			if c.stmt(child) {
				return true
			}
		}
	case *ir.FuncStmt:
	case *ir.Decl:
		c.move(c.slot(n.Var), ref(c.val(n.Init)))
	case *ir.Assign:
		c.move(c.slot(n.Var), ref(c.val(n.Value)))
	case *ir.Eval:
		c.val(n.X)
	case *ir.Return:
		c.pos(c.site)
		if n.Value != nil {
			c.move(c.returnReg, ref(c.val(n.Value)))
		}
		c.leave(exit{})
		return true
	case *ir.ConstructorBody:
		end := &label{}
		c.constructors = append(c.constructors, exit{end, len(c.cleanups)})
		c.stmt(n.Body)
		c.constructors = c.constructors[:len(c.constructors)-1]
		c.mark(end)
	case *ir.ConstructorReturn:
		c.leave(c.constructors[len(c.constructors)-1])
		return true
	case *ir.If:
		c.pos(c.site)
		other, end := &label{}, &label{}
		c.ifZero(0x38, c.condition(n.Cond), other)
		left := c.stmt(n.Then)
		if n.Else == nil {
			c.mark(other)
			return false
		}
		if !left {
			c.jump(end)
		}
		c.mark(other)
		right := c.stmt(n.Else)
		c.mark(end)
		return left && right
	case *ir.While:
		c.loopStmt(n.Cond, n.Body, nil)
	case *ir.For:
		c.stmt(n.Init)
		c.loopStmt(n.Cond, n.Body, n.Post)
	case *ir.Break:
		c.leave(c.loops[len(c.loops)-1].stop)
		return true
	case *ir.Continue:
		c.leave(c.loops[len(c.loops)-1].next)
		return true
	case *ir.Throw:
		c.pos(c.site)
		c.throw(c.val(n.X))
		return true
	case *ir.Try:
		return c.tryStmt(n)
	case *ir.IndexSet:
		c.indexSet(n)
	case *ir.ObjectSet:
		c.objectSet(n)
	case *ir.StaticSet:
		s := c.b.statics[n.Init]
		c.invoke(invokeStatic, s.getter)
		c.staticSet(s.value, c.val(n.Value))
	default:
		unsupported(c.site, "unsupported statement %T", s)
	}
	return false
}
func (c *compiler) loopStmt(cond ir.Expr, body *ir.Block, post ir.Stmt) {
	head, next, stop := &label{}, &label{}, &label{}
	c.mark(head)
	c.emit(0) // a loop with an empty body still has a nonzero back edge
	if cond != nil {
		c.ifZero(0x38, c.condition(cond), stop)
	}
	depth := len(c.cleanups)
	c.loops = append(c.loops, loop{exit{stop, depth}, exit{next, depth}})
	c.stmt(body)
	c.loops = c.loops[:len(c.loops)-1]
	c.mark(next)
	c.stmt(post)
	c.jump(head)
	c.mark(stop)
}
func (c *compiler) leave(e exit) {
	if e.depth < len(c.cleanups) {
		cleanup := c.cleanups[len(c.cleanups)-1]
		l := &label{}
		cleanup.exits = append(cleanup.exits, cleanupExit{l, e})
		c.jump(l)
	} else if e.dest != nil {
		c.jump(e.dest)
	} else {
		c.ret(c.m.ref.proto.result, c.returnReg)
	}
}

func (c *compiler) val(e ir.Expr) register {
	if e == nil {
		unsupported(c.site, "missing value")
	}
	switch n := e.(type) {
	case *ir.Null:
		requireDesc(n.T, c.site)
		return c.const32(0)
	case *ir.IntConst:
		return c.bigConst(types.Big(n.T, n.Value).String())
	case *ir.CharConst:
		return c.boxInt(c.const32(int32(n.Value)))
	case *ir.BoolConst:
		var v int32
		if n.Value {
			v = 1
		}
		return c.boxBool(c.const32(v))
	case *ir.FloatConst:
		return c.boxFloat(c.const64(math.Float64bits(n.Value)))
	case *ir.StringConst:
		return c.string(n.Value)
	case *ir.Load:
		return c.slot(n.Var)
	case *ir.RequireValue:
		v := c.val(n.X)
		c.pos(n.Site)
		load, local := n.X.(*ir.Load)
		if !local || !c.present[load.Var] {
			c.nonnull(v)
		}
		return v
	case *ir.IsNull:
		return c.boxBool(c.test(func(l *label) { c.ifZero(0x38, c.val(n.X), l) }))
	case *ir.CallFunc:
		args := make([]operand, len(n.Args))
		for i, v := range n.Args {
			args[i] = ref(c.val(v))
		}
		c.pos(n.Site)
		return c.invoke(invokeStatic, c.b.methods[n.Func], args...)
	case *ir.CallValue:
		return c.callValue(n)
	case *ir.FuncRef:
		return c.makeCallable(n.Func, false, 0)
	case *ir.Lambda:
		return c.makeCallable(n.Func, false, 0)
	case *ir.BoundMethod:
		return c.makeCallable(n.Func, true, c.val(n.Receiver))
	case *ir.Compare:
		return c.boxBool(c.test(func(l *label) { c.compare(n, l) }))
	case *ir.Logic, *ir.Not:
		return c.boxBool(c.condition(e))
	case *ir.Arith:
		return c.arith(n)
	case *ir.Bits:
		return c.bits(n)
	case *ir.Complement:
		return c.complement(n)
	case *ir.Shift:
		return c.shift(n)
	case *ir.Neg:
		v := c.floatValue(c.val(n.X))
		out := c.take(2)
		c.move(4, wide(v))
		c.emit(0x4080)
		c.move(out, wide(0))
		return c.boxFloat(out)
	case *ir.FloatTest:
		v := c.floatValue(c.val(n.X))
		check := func(name string) register { return c.call(invokeStatic, floatDesc, name, "Z", []string{"D"}, wide(v)) }
		if n.Name == "isNaN" {
			return c.boxBool(check("isNaN"))
		}
		return c.boxBool(c.test(func(l *label) {
			no := &label{}
			c.ifZero(0x39, check("isNaN"), no)
			c.ifZero(0x38, check("isInfinite"), l)
			c.mark(no)
		}))
	case *ir.Convert:
		return c.convert(n)
	case *ir.Concat:
		result := c.string("")
		for _, part := range n.Parts {
			result = c.concat(result, c.val(part))
		}
		return result
	case *ir.ArrayLit:
		return c.arrayLit(n)
	case *ir.ArrayLen:
		return c.boxInt(c.listSize(c.val(n.X)))
	case *ir.ArrayPush:
		c.listAdd(c.val(n.X), c.val(n.V))
		return 0
	case *ir.ArrayPop:
		list := c.val(n.X)
		size := c.listSize(list)
		nonempty := &label{}
		c.ifZero(0x3c, size, nonempty)
		c.fault(types.RangeErrorT, 11, "pop from an empty array")
		c.mark(nonempty)
		index := c.take(1)
		c.emit(0xd8|uint16(index)<<8, uint16(size)|0xff00)
		return c.listRemove(list, index, n.Type())
	case *ir.ArrayCall:
		return c.arrayCall(n)
	case *ir.Index:
		list, index := c.val(n.X), c.val(n.I)
		return c.listGet(list, c.checkedIndex(list, index, false), n.Type())
	case *ir.IndexOld:
		return c.old[len(c.old)-1]
	case *ir.SetLit:
		return c.setLit(n)
	case *ir.SetCall:
		return c.setCall(n)
	case *ir.StructLit:
		return c.structLit(n)
	case *ir.ObjectNew:
		r := c.array(objectArray, c.const32(int32(len(n.Fields)+1)))
		base := c.next
		for i, v := range n.Fields {
			c.arrayPut(r, c.const32(int32(i)), c.val(v))
			c.next = base
		}
		c.arrayPut(r, c.const32(int32(len(n.Fields))), c.string(n.T.Name))
		return r
	case *ir.GetField:
		return c.arrayGet(c.val(n.X), c.const32(int32(n.Index)), requireDesc(n.Type(), c.site))
	case *ir.ObjectGet:
		return c.arrayGet(c.val(n.X), c.const32(int32(n.Index)), requireDesc(n.Type(), c.site))
	case *ir.WithField:
		return c.withField(n)
	case *ir.StaticGet:
		return c.invoke(invokeStatic, c.b.statics[n.Init].getter)
	case *ir.CallNative:
		return c.native(n)
	case *ir.NewError:
		msg, id := c.string(""), c.boxInt(c.const32(0))
		if n.Message != nil {
			msg = c.val(n.Message)
		}
		if n.ID != nil {
			id = c.val(n.ID)
		}
		return c.newError(n.T, msg, id)
	case *ir.Field:
		return c.errorField(n)
	case *ir.Trace:
		c.trace(n)
		return 0
	default:
		unsupported(c.site, "unsupported expression %T", e)
	}
	return 0
}

func (c *compiler) condition(e ir.Expr) register {
	switch n := e.(type) {
	case *ir.Compare:
		return c.test(func(l *label) { c.compare(n, l) })
	case *ir.Logic:
		r := c.take(1)
		x := c.condition(n.X)
		c.move(r, word(x))
		done := &label{}
		if n.Op == ir.OpOr {
			c.ifZero(0x39, x, done)
		} else {
			c.ifZero(0x38, x, done)
		}
		c.move(r, word(c.condition(n.Y)))
		c.mark(done)
		return r
	case *ir.Not:
		return c.test(func(l *label) { c.ifZero(0x38, c.condition(n.X), l) })
	default:
		return c.call(invokeVirtual, boolDesc, "booleanValue", "Z", nil, ref(c.val(e)))
	}
}
func (c *compiler) test(yesBranch func(*label)) register {
	r := c.take(1)
	yes, end := &label{}, &label{}
	yesBranch(yes)
	c.move(r, word(c.const32(0)))
	c.jump(end)
	c.mark(yes)
	c.move(r, word(c.const32(1)))
	c.mark(end)
	return r
}

func (c *compiler) makeCallable(f *ir.Func, bound bool, receiver register) register {
	out := c.array(objectArray, c.const32(2))
	id := int32(c.b.ids[f] * 2)
	if bound {
		id++
	}
	c.arrayPut(out, c.const32(0), c.boxInt(c.const32(id)))
	if bound {
		c.arrayPut(out, c.const32(1), receiver)
	}
	return out
}
func (c *compiler) callValue(n *ir.CallValue) register {
	fn := c.val(n.Callee)
	actual := make([]operand, len(n.Args))
	for i, x := range n.Args {
		actual[i] = ref(c.val(x))
	}
	c.pos(n.Site)
	return c.dispatchedValue(fn, n.Callee.Type(), actual)
}

func (c *compiler) dispatchedValue(fn register, calleeType *types.Type, actual []operand) register {
	id := c.intValue(c.arrayGet(fn, c.const32(0), bigDesc))
	result := c.take(1)
	out := &label{}
	base := c.next
	for _, candidate := range c.b.callables {
		f := candidate.function
		paramTypes := f.Type.Params
		if candidate.bound {
			paramTypes = paramTypes[1:]
		}
		if !types.Identical(types.NewFunc(paramTypes, f.Type.Result), calleeType) {
			continue
		}
		c.next = base
		code := int32(c.b.ids[f] * 2)
		next := &label{}
		args := actual
		if candidate.bound {
			code++
		}
		c.ifPair(0x33, word(id), word(c.const32(code)), next)
		if candidate.bound {
			recv := c.arrayGet(fn, c.const32(1), desc(f.Type.Params[0]))
			args = append([]operand{ref(recv)}, actual...)
		}
		v := c.invoke(invokeStatic, c.b.methods[f], args...)
		if calleeType.Result.Kind != types.Void {
			c.move(result, ref(v))
		}
		c.jump(out)
		c.mark(next)
	}
	c.next = base
	c.unreachable()
	c.mark(out)
	return result
}
