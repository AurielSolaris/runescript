package runtime

import (
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"slices"
)

// frame is one function call. The lowerer assigns every local a slot.
type frame struct {
	vars []Value
	ret  Value
	args []Value
	regs []scalar
}

// reserveArgs gives each pending call a separate region of the caller's
// storage. Nested argument evaluation can grow the backing array.
func (f *frame) reserveArgs(n int) int {
	start := len(f.args)
	f.args = slices.Grow(f.args, n)[:start+n]
	return start
}

func (f *frame) releaseArgs(start int) {
	clear(f.args[start:])
	f.args = f.args[:start]
}

func (in *interp) acquireFrame(site diagnostics.Span) *frame {
	if in.depth >= MaxCallDepth {
		in.fail(diagnostics.RunCallDepth, site, "maximum call depth (%d) exceeded", MaxCallDepth)
	}
	if in.depth == len(in.frames) {
		in.frames = append(in.frames, &frame{})
	}
	fr := in.frames[in.depth]
	in.depth++
	return fr
}

// call invokes f, a named function or a lambda, from site. Each call has
// its own frame: there is no access to the caller's variables.
func (in *interp) call(f *ir.Func, args []Value, site diagnostics.Span) Value {
	fr := in.acquireFrame(site)
	if in.registers != nil {
		if code := in.registerCode(f); code != nil {
			regs := fr.registersFor(code)
			for i, param := range f.Params {
				regs[param.Slot] = packScalar(args[i])
			}
			result := in.runRegisters(fr, code, regs)
			in.releaseCalls(in.depth - 1)
			return result.value(f.Type.Result)
		}
	}
	return in.callClosure(fr, f, args)
}

func (in *interp) callClosure(fr *frame, f *ir.Func, args []Value) Value {
	if cap(fr.vars) < f.FrameSlots {
		fr.vars = make([]Value, f.FrameSlots)
	} else {
		fr.vars = fr.vars[:f.FrameSlots]
	}
	for i, p := range f.Params {
		fr.vars[p.Slot] = args[i]
	}
	if in.code == nil {
		in.block(fr, f.Body)
	} else {
		body := in.code[f]
		if body == nil {
			body = compileBlock(f.Body)
			in.code[f] = body
		}
		body(in, fr)
	}
	// A throw skips this decrement. The catch or finally that handles it
	// restores the depth at entry to the try statement.
	result := fr.ret
	in.releaseCalls(in.depth - 1)
	return result
}

func (in *interp) releaseCalls(depth int) {
	for in.depth > depth {
		in.depth--
		f := in.frames[in.depth]
		clear(f.vars)
		f.vars = f.vars[:0]
		// A fault can unwind a register call while its argument region is live.
		f.releaseArgs(0)
		f.ret = Value{}
	}
}
