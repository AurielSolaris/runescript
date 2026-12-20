package runtime

import (
	"fmt"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
	"strconv"
	"strings"
)

// ErrorValue is a RuneScript error: one created with `new`, or one the
// runtime raised for a failed operation.
type ErrorValue struct {
	Type    *types.Type
	Message string
	ID      int64
	// Code is the diagnostic an uncaught error is reported with: the
	// runtime error's own code, or RunUncaught for one created with new.
	Code diagnostics.Code
	// Site is where it was raised: the failed operation, or the first
	// throw statement that threw it. Set reports whether it is known.
	Site diagnostics.Span
	Set  bool
}

// String is how trace prints an error, as ActionScript 3's
// Error.toString does: "RangeError: message", or the name alone.
func (e *ErrorValue) String() string {
	if e.Message == "" {
		return e.Type.Name
	}
	return e.Type.Name + ": " + e.Message
}

// thrown carries an error being thrown through the interpreter.
type thrown struct{ err *ErrorValue }

// faultTypes are the error types of the runtime errors that can be caught.
// Exceeding the call depth (RUN-001) cannot be caught.
var faultTypes = map[diagnostics.Code]*types.Type{
	diagnostics.RunOverflow:     types.RangeErrorT,
	diagnostics.RunDivideByZero: types.RangeErrorT,
	diagnostics.RunNativeFailed: types.ErrorT,
	diagnostics.RunSetDuplicate: types.ErrorT,
	diagnostics.RunIndex:        types.RangeErrorT,
	diagnostics.RunShift:        types.RangeErrorT,
	diagnostics.RunNullValue:    types.TypeErrorT,
}

// ErrorID is the errorID of a runtime error: its code's number, e.g. 2 for
// ASX-RUN-002.
func ErrorID(code diagnostics.Code) int64 {
	n, _ := strconv.ParseInt(string(code)[strings.LastIndex(string(code), "-")+1:], 10, 64)
	return n
}

// Error is a runtime failure with the source location that caused it.
type Error struct {
	Diag *diagnostics.Diagnostic
}

func (e *Error) Error() string { return e.Diag.Error() }

// fail raises a runtime error. Those with an error type are thrown and can
// be caught; the others stop the program.
func (in *interp) fail(code diagnostics.Code, span diagnostics.Span, format string, args ...any) {
	if t, ok := faultTypes[code]; ok {
		in.raise(t, code, span, fmt.Sprintf(format, args...))
	}
	in.fatal = true
	panic(&Error{diagnostics.New(code, span, format, args...)})
}

// raise throws an error of type t raised by the runtime at span.
func (in *interp) raise(t *types.Type, code diagnostics.Code, span diagnostics.Span, msg string) {
	in.throw(&ErrorValue{Type: t, Message: msg, ID: ErrorID(code), Code: code, Site: span, Set: true})
}

func (in *interp) throw(err *ErrorValue) {
	in.raising = err
	panic(thrown{err})
}

// uncaught is the runtime error reported for an error that nothing caught.
func uncaught(e *ErrorValue) *Error {
	if e.Code != diagnostics.RunUncaught {
		return &Error{diagnostics.New(e.Code, e.Site, "%s", e.Message)}
	}
	return &Error{diagnostics.New(e.Code, e.Site, "uncaught %s", e.String())}
}

// ice reports IR the interpreter cannot run. ir.Verify and the driver rule
// it out, so reaching it is a compiler bug.
func ice(format string, args ...any) {
	panic("runtime: internal compiler error: " + fmt.Sprintf(format, args...))
}

func (in *interp) tryStmt(f *frame, s *ir.Try) (c control) {
	if s.Finally != nil {
		depth, olds := in.depth, len(in.olds)
		defer func() {
			if in.fatal {
				return
			}
			// Any error in flight goes on after the block, unless the
			// block throws one of its own, which replaces it, or returns,
			// breaks, or continues, which discards it.
			raising := in.raising
			in.releaseCalls(depth)
			in.olds = in.olds[:olds]
			in.raising = nil
			if fc := in.block(f, s.Finally); fc != ctlNone {
				if raising != nil {
					recover()
				}
				c = fc
				return
			}
			in.raising = raising
		}()
	}
	return in.tryCatch(f, s)
}

func (in *interp) tryCatch(f *frame, s *ir.Try) control {
	if len(s.Catches) == 0 {
		return in.block(f, s.Body)
	}
	depth, olds := in.depth, len(in.olds)
	var clause *ir.Catch
	c, err := func() (c control, err *ErrorValue) {
		defer func() {
			e := in.raising
			if in.fatal || e == nil {
				return
			}
			for _, cl := range s.Catches {
				if types.IsSubtype(e.Type, cl.T) {
					recover()
					in.raising, clause, err = nil, cl, e
					return
				}
			}
		}()
		return in.block(f, s.Body), nil
	}()
	if err == nil {
		return c
	}
	in.releaseCalls(depth)
	in.olds = in.olds[:olds]
	f.vars[clause.Var.Slot] = Value{Kind: types.Error, Err: err}
	return in.block(f, clause.Body)
}

func (in *interp) requireValue(v Value, site diagnostics.Span) Value {
	if v.Null {
		in.fail(diagnostics.RunNullValue, site, "operation requires a non-null value")
	}
	return v
}
