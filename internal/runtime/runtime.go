// Package runtime is a tree-walking interpreter for RuneScript programs.
//
// It runs the typed IR (internal/ir), the same verified representation the
// JavaScript back end compiles, so both targets start from one lowering of
// the checked program and the IR verifier guards both. Every expression in
// the IR has a concrete type, every name is resolved to its declaration,
// and every operation that can fail carries the source location its error
// is reported at.
package runtime

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
	"github.com/AurielSolaris/runescript/stdlib"
	"io"
)

// MaxCallDepth bounds recursion so runaway programs report an error instead
// of exhausting the Go stack. It is an implementation limit, not language
// semantics.
const MaxCallDepth = 10000

type interp struct {
	out          io.Writer
	env          *stdlib.Env
	depth        int
	code         map[*ir.Func]statement
	registers    map[*ir.Func]*registerCode
	staticFields map[*ir.Func]staticValue
	frames       []*frame
	// raising is the error being thrown, from the throw (or failed
	// operation) until a catch clause catches it, and fatal is set once an
	// error that cannot be caught is raised. Try statements look at them
	// instead of recovering the panic in every frame: a finally block runs
	// while the panic goes on, and a catch clause recovers only an error it
	// catches. Each error is raised once, so unwinding is linear in the
	// call depth.
	raising *ErrorValue
	fatal   bool
	// olds are the old elements of the compound element assignments
	// (a[i] += v) being evaluated, innermost last (ir.IndexOld).
	olds []Value

	asyncPending  asyncQueue
	asyncFailures []*asyncTask
	asyncOrder    uint64
}

// Run executes the program's entry point and returns main's result as the
// process exit code. The program must have passed
// ir.Verify, and must not call extern (JavaScript) functions or use
// rune:dom, which only the JavaScript target can run.
func Run(p *ir.Program, out io.Writer) (code int, err error) {
	return RunEnv(p, stdlib.NewEnv(out, io.Discard, nil, nil))
}

// RunEnv is Run with the program's environment: trace and io.print write
// to env.Stdout, io.error and io.warn to env.Stderr, and so on.
func RunEnv(p *ir.Program, env *stdlib.Env) (code int, err error) {
	return runEnv(p, env, nil, nil)
}

// RunCompiledEnv executes verified IR with Go closures for control flow and
// common expressions. RunEnv is the tree-walking reference.
func RunCompiledEnv(p *ir.Program, env *stdlib.Env) (int, error) {
	return runEnv(p, env, make(map[*ir.Func]statement), nil)
}

// RunRegisterEnv executes verified scalar functions with the experimental
// register VM. Other functions use the closure engine.
func RunRegisterEnv(p *ir.Program, env *stdlib.Env) (int, error) {
	return runEnv(p, env, make(map[*ir.Func]statement), make(map[*ir.Func]*registerCode))
}

// CachedRunner runs an immutable, verified program repeatedly, retaining lazily
// compiled code between runs. Each run gets fresh execution state. Calls to the
// returned function must be sequential.
func CachedRunner(p *ir.Program, useRegisters bool) func(*stdlib.Env) (int, error) {
	if d := p.NonBoardDiagnostic("the Go VM"); d != nil {
		return func(*stdlib.Env) (int, error) { return 0, d }
	}
	if d := ir.InlineNativeDiagnostic(p, "the Go VM"); d != nil {
		return func(*stdlib.Env) (int, error) { return 0, d }
	}
	closures := make(map[*ir.Func]statement)
	var registers map[*ir.Func]*registerCode
	if useRegisters {
		registers = make(map[*ir.Func]*registerCode)
	}
	return func(env *stdlib.Env) (int, error) {
		return runCompatible(p, env, closures, registers)
	}
}

func runEnv(p *ir.Program, env *stdlib.Env, codeCache map[*ir.Func]statement, registers map[*ir.Func]*registerCode) (code int, err error) {
	if d := p.NonBoardDiagnostic("the Go VM"); d != nil {
		return 0, d
	}
	if d := ir.InlineNativeDiagnostic(p, "the Go VM"); d != nil {
		return 0, d
	}
	return runCompatible(p, env, codeCache, registers)
}

func runCompatible(p *ir.Program, env *stdlib.Env, codeCache map[*ir.Func]statement, registers map[*ir.Func]*registerCode) (code int, err error) {
	out := env.Stdout
	if len(p.Externs) > 0 {
		// The driver reports this as ASX-TARGET-002 before calling Run.
		return 0, fmt.Errorf("the program calls extern function '%s'; only the JavaScript target can run it", p.Externs[0].Name)
	}
	in := &interp{out: out, env: env, code: codeCache, registers: registers}
	defer env.CloseGraphics()
	defer env.CloseUIDesktop()
	defer env.CloseFileReaders()
	defer env.CloseHTTPStreams()
	defer env.CloseSockets()
	defer env.CloseUnixHandles()
	defer func() {
		if r := recover(); r != nil {
			switch r := r.(type) {
			case *diagnostics.Diagnostic:
				err = r
			case *Error:
				err = r
			case thrown:
				err = uncaught(r.err)
			default:
				panic(r)
			}
		}
	}()
	result := in.requireValue(in.call(p.Entry, nil, p.EntrySite), p.EntrySite)
	in.finishTasks()
	return int(result.Int), nil
}

// callValue prepends a bound receiver while ordinary functions use their
// existing argument storage.
func (in *interp) callValue(f Value, args []Value, site ir.Span) Value {
	if f.Obj != nil {
		args = append([]Value{{Kind: types.Class, Obj: f.Obj}}, args...)
	} else if f.St != nil {
		args = append([]Value{{Kind: types.Struct, St: f.St}}, args...)
	}
	return in.call(f.Fn, args, site)
}

type staticValue struct {
	value        Value
	initializing bool
}

func (in *interp) staticGet(f *ir.Func, site ir.Span) Value {
	if cell, ok := in.staticFields[f]; ok {
		if cell.initializing {
			in.fail(diagnostics.RunNativeFailed, site, "cyclic static field initialization")
		}
		return cell.value
	}
	if in.staticFields == nil {
		in.staticFields = make(map[*ir.Func]staticValue)
	}
	in.staticFields[f] = staticValue{initializing: true}
	complete := false
	defer func() {
		if !complete {
			delete(in.staticFields, f)
		}
	}()
	value := in.call(f, nil, site)
	in.staticFields[f] = staticValue{value: value}
	complete = true
	return value
}
