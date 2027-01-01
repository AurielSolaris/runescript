package dexgen

import (
	"cmp"
	"slices"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

func (b *program) buildErrors() {
	for _, t := range types.ErrorTypes {
		owner := errorDesc(t)
		super := "Ljava/lang/RuntimeException;"
		if t.Super != nil {
			super = errorDesc(t.Super)
		}
		class := b.d.addClass(owner, super)
		m := &method{ref: b.d.method(owner, "<init>", "V", stringDesc, bigDesc), flags: 0x10001}
		class.methods = append(class.methods, m)
		b.errors[t] = m.ref
		a := assembler{}
		a.init(b.d, m, 3)
		a.parameter(8, 'L')
		a.parameter(9, 'L')
		a.parameter(10, 'L')
		if t.Super == nil {
			a.call(invokeDirect, super, "<init>", "V", []string{stringDesc}, ref(8), ref(9))
			b.errorID = b.d.field(owner, "errorID", bigDesc)
			class.fields = append(class.fields, &field{b.errorID, 0x0011})
			a.move(4, ref(10))
			a.move(5, ref(8))
			a.emit(0x545b) // iput-object v4, v5
			a.index(&b.errorID.symbol, false)
		} else {
			a.call(invokeDirect, super, "<init>", "V", []string{stringDesc, bigDesc}, ref(8), ref(9), ref(10))
		}
		a.ret("V", 0)
		a.finish()
	}
}
func (c *compiler) newError(t *types.Type, msg, id register) register {
	out := c.new(errorDesc(t))
	c.invoke(invokeDirect, c.b.errors[t], ref(out), ref(msg), ref(id))
	return out
}
func (c *compiler) fault(t *types.Type, id int32, message string) {
	c.throw(c.newError(t, c.string(message), c.boxInt(c.const32(id))))
}
func (c *compiler) nonnull(r register) {
	good := &label{}
	base := c.next
	c.ifZero(0x39, r, good)
	c.fault(types.TypeErrorT, 13, "operation requires a non-null value")
	c.mark(good)
	c.next = base
}
func (c *compiler) unreachable() {
	const typ = "Ljava/lang/AssertionError;"
	out := c.new(typ)
	c.call(invokeDirect, typ, "<init>", "V", nil, ref(out))
	c.throw(out)
}
func (c *compiler) errorField(n *ir.Field) register {
	v := c.val(n.X)
	switch n.Name {
	case "message":
		return c.call(invokeVirtual, runeError, "getMessage", stringDesc, nil, ref(v))
	case "errorID":
		c.move(5, ref(v))
		c.emit(0x5054)
		c.index(&c.b.errorID.symbol, false)
		r := c.take(1)
		c.move(r, ref(0))
		return r
	case "name":
		class := c.call(invokeVirtual, objectDesc, "getClass", "Ljava/lang/Class;", nil, ref(v))
		return c.call(invokeVirtual, "Ljava/lang/Class;", "getSimpleName", stringDesc, nil, ref(class))
	default:
		unsupported(c.site, "error property %s", n.Name)
	}
	return 0
}
func (c *compiler) tryStmt(n *ir.Try) bool {
	normal, done := &label{}, &label{}
	var state cleanup
	var hand []catchLabel
	if n.Finally != nil {
		c.cleanups = append(c.cleanups, &state)
	}
	for _, h := range n.Catches {
		hand = append(hand, catchLabel{errorDesc(h.T), &label{}})
	}
	finalHandler := &label{}
	finalHandlers := []catchLabel{{runeError, finalHandler}}
	begin := c.pc()
	bodyReturns := c.stmt(n.Body)
	end := c.pc()
	if !bodyReturns {
		c.jump(normal)
	}
	if n.Finally != nil {
		hand = append(hand, finalHandlers...)
	}
	c.protect(begin, end, hand)
	hasNormal := !bodyReturns
	for i, h := range n.Catches {
		c.mark(hand[i].label)
		c.emit(0x0d | uint16(c.slot(h.Var))<<8)
		begin := c.pc()
		caughtReturns := c.stmt(h.Body)
		end := c.pc()
		if !caughtReturns {
			c.jump(normal)
			hasNormal = true
		}
		if n.Finally != nil {
			c.protect(begin, end, finalHandlers)
		}
	}
	if n.Finally == nil {
		if hasNormal {
			c.mark(normal)
		}
		return !hasNormal
	}

	c.cleanups = c.cleanups[:len(c.cleanups)-1]
	c.mark(finalHandler)
	r := c.exceptions[n]
	c.emit(0x0d | uint16(r)<<8)
	if !c.stmt(n.Finally) {
		c.throw(r)
	}
	for _, pending := range state.exits {
		c.mark(pending.at)
		if !c.stmt(n.Finally) {
			c.leave(pending.target)
		}
	}
	if !hasNormal {
		return true
	}
	c.mark(normal)
	if c.stmt(n.Finally) {
		return true
	}
	c.mark(done)
	return false
}
func (c *compiler) protect(start, end int, handlers []catchLabel) {
	if start != end && len(handlers) != 0 {
		c.regions = append(c.regions, protected{start, end, handlers})
	}
}

type boundary struct {
	pc     int
	region int
	start  bool
}

func (c *compiler) finishRegions() {
	points := make([]boundary, 0, 2*len(c.regions))
	for i, r := range c.regions {
		points = append(points, boundary{r.begin, i, true}, boundary{r.end, i, false})
	}
	slices.SortFunc(points, func(a, b boundary) int { return cmp.Compare(a.pc, b.pc) })
	var active []int
	last := 0
	for _, event := range points {
		if event.pc > last && len(active) != 0 {
			var handlers []handler
			seen := map[string]bool{}
			for _, idx := range active {
				for _, h := range c.regions[idx].handlers {
					if !seen[h.typ] && !seen[runeError] {
						handlers = append(handlers, handler{h.typ, h.label.pc})
						seen[h.typ] = true
					}
				}
			}
			prev := len(c.m.tries) - 1
			if prev >= 0 && c.m.tries[prev].end == last && event.pc-c.m.tries[prev].start <= 65535 &&
				slices.Equal(c.m.tries[prev].handlers, handlers) {
				c.m.tries[prev].end = event.pc
			} else {
				c.m.tries = append(c.m.tries, tryRegion{last, event.pc, handlers})
			}
		}
		if event.start {
			active = append(active, event.region)
			slices.Sort(active) // lowering records inner regions before enclosing regions
		} else {
			i := slices.Index(active, event.region)
			active = slices.Delete(active, i, i+1)
		}
		last = event.pc
	}
}

func (b *program) compileStatic(f *ir.Func, s static) {
	m := &method{ref: s.getter, flags: 0x000a}
	b.class.methods = append(b.class.methods, m)
	c := compiler{b: b, site: f.Span}
	c.init(b.d, m, 0)
	c.pos(f.Span)
	state := c.staticGet(s.state)
	init, ready := &label{}, &label{}
	c.ifZero(0x38, state, init)
	check := c.call(invokeVirtual, boolDesc, "booleanValue", "Z", nil, ref(state))
	c.ifZero(0x39, check, ready)
	c.fault(types.ErrorT, 4, "cyclic static field initialization")
	c.mark(init)
	c.staticSet(s.state, c.boxBool(c.const32(0)))
	begin := c.pc()
	value := c.invoke(invokeStatic, b.methods[f])
	end := c.pc()
	c.staticSet(s.value, value)
	c.staticSet(s.state, c.boxBool(c.const32(1)))
	c.ret(m.ref.proto.result, value)
	h := c.pc()
	errorReg := c.take(1)
	c.emit(0x0d | uint16(errorReg)<<8)
	c.staticSet(s.state, c.const32(0))
	c.throw(errorReg)
	c.m.tries = []tryRegion{{begin, end, []handler{{runeError, h}}}}
	c.mark(ready)
	c.ret(m.ref.proto.result, c.staticGet(s.value))
	c.finish()
}
