package runtime

import (
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// checkIndex returns i if it is an index of a, and throws a RangeError
// otherwise.
func (in *interp) checkIndex(a *ArrayValue, i Value, span diagnostics.Span) int64 {
	// A uint64 above MaxInt64 has a negative carrier and cannot index a slice.
	n := a.length()
	if i.Int < 0 || i.Int >= int64(n) {
		in.fail(diagnostics.RunIndex, span, "index %s is out of range for an array of length %d", i.big(), n)
	}
	return i.Int
}

// indexSet runs a[i] = v or a[i] op= v (ir.IndexSet): the array, then the
// index, are evaluated once. For a compound assignment, the old element
// is read (checking the index) before the value is evaluated; the index is
// checked again when storing, since evaluating the value may have
// shortened the array.
func (in *interp) indexSet(f *frame, s *ir.IndexSet) {
	a := in.expr(f, s.X).Arr
	i := in.expr(f, s.I)
	var v Value
	if s.Compound {
		in.olds = append(in.olds, a.get(in.checkIndex(a, i, s.Site)))
		v = in.expr(f, s.Value)
		in.olds = in.olds[:len(in.olds)-1]
	} else {
		v = in.expr(f, s.Value)
	}
	a.set(in.checkIndex(a, i, s.Site), v)
}

// objectSet runs o.f = v or o.f op= v (ir.ObjectSet): the object is
// evaluated first, then the value, which reads the old field through
// ir.IndexOld for a compound assignment.
func (in *interp) objectSet(f *frame, s *ir.ObjectSet) {
	o := in.expr(f, s.X).Obj
	var v Value
	if s.Compound {
		in.olds = append(in.olds, o.Fields[s.Index])
		v = in.expr(f, s.Value)
		in.olds = in.olds[:len(in.olds)-1]
	} else {
		v = in.expr(f, s.Value)
	}
	o.Fields[s.Index] = v
}

// arrayCall runs an array method (ir.ArrayCall).
func (in *interp) arrayCall(f *frame, e *ir.ArrayCall) Value {
	a := in.expr(f, e.X).Arr
	defer f.releaseArgs(len(f.args))
	args := in.evalArgs(f, e.Args)
	void := Value{Kind: types.Void}
	switch e.Method {
	case "insert":
		n := args[0].big()
		length := a.length()
		if !n.IsInt64() || n.Int64() < 0 || n.Int64() > int64(length) {
			in.fail(diagnostics.RunIndex, e.Site, "index %s is out of range for inserting into an array of length %d", n, length)
		}
		a.insert(n.Int64(), args[1])
		return void
	case "removeAt":
		return a.remove(in.checkIndex(a, args[0], e.Site))
	case "slice":
		lo, hi := args[0].big(), args[1].big()
		n := int64(a.length())
		if !lo.IsInt64() || !hi.IsInt64() || lo.Int64() < 0 || lo.Int64() > hi.Int64() || hi.Int64() > n {
			in.fail(diagnostics.RunIndex, e.Site, "slice [%s, %s) is out of range for an array of length %d", lo, hi, n)
		}
		return Value{Kind: types.Array, Arr: a.slice(lo.Int64(), hi.Int64())}
	case "indexOf", "contains":
		at := -1
		for i := range a.length() {
			if compare(ir.OpEqual, a.get(int64(i)), args[0]) {
				at = i
				break
			}
		}
		if e.Method == "contains" {
			return boolean(at >= 0)
		}
		return Value{Kind: types.Signed, Int: int64(at)}
	case "reverse":
		a.reverse()
		return void
	case "sort":
		less := func(x, y Value) bool {
			return compare(ir.OpLess, in.requireValue(x, e.Site), in.requireValue(y, e.Site))
		}
		if len(args) == 1 {
			fn := args[0]
			less = func(x, y Value) bool { return in.requireValue(in.callValue(fn, []Value{x, y}, e.Site), e.Site).Bool }
		}
		a.sort(less)
		return void
	}
	ice("unknown array method %q", e.Method)
	return Value{}
}

// mergeSort sorts a[lo:hi] stably with a top-down merge sort, using tmp
// (as long as a) for merging. The JavaScript runtime (msort in runtime.js)
// runs the same steps, so a sort function is called with the same
// arguments in the same order on both targets. Sorting works on a copy of
// the array, which replaces its contents only when sorting finishes: an
// error thrown by the sort function leaves the array unchanged.
func mergeSort[T any](a, tmp []T, lo, hi int, less func(x, y T) bool) {
	if hi-lo < 2 {
		return
	}
	mid := lo + (hi-lo)/2
	mergeSort(a, tmp, lo, mid, less)
	mergeSort(a, tmp, mid, hi, less)
	i, j, k := lo, mid, lo
	for i < mid && j < hi {
		if less(a[j], a[i]) {
			tmp[k] = a[j]
			j++
		} else {
			tmp[k] = a[i]
			i++
		}
		k++
	}
	k += copy(tmp[k:], a[i:mid])
	copy(tmp[k:], a[j:hi])
	copy(a[lo:hi], tmp[lo:hi])
}
