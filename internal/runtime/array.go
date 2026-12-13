package runtime

import (
	"slices"

	"github.com/AurielSolaris/runescript/internal/types"
)

// ArrayValue holds one backing slice shared by all aliases. Numeric arrays
// store their type once and retain a presence bit on each scalar.
type ArrayValue struct {
	elem    *types.Type // non-nil for compact numeric storage
	numbers []scalar
	values  []Value
}

func newArray(elem *types.Type, length int) *ArrayValue {
	switch elem.Kind {
	case types.Signed, types.Unsigned, types.Float:
		return &ArrayValue{elem: elem, numbers: make([]scalar, length)}
	default:
		return &ArrayValue{values: make([]Value, length)}
	}
}

func (a *ArrayValue) length() int {
	if a.elem != nil {
		return len(a.numbers)
	}
	return len(a.values)
}

func (a *ArrayValue) get(i int64) Value {
	if a.elem != nil {
		return a.numbers[i].value(a.elem)
	}
	return a.values[i]
}

func (a *ArrayValue) set(i int64, v Value) {
	if a.elem != nil {
		a.numbers[i] = packScalar(v)
	} else {
		a.values[i] = v
	}
}

func (a *ArrayValue) push(v Value) {
	if a.elem != nil {
		a.numbers = append(a.numbers, packScalar(v))
	} else {
		a.values = append(a.values, v)
	}
}

func (a *ArrayValue) insert(i int64, v Value) {
	if a.elem != nil {
		a.numbers = slices.Insert(a.numbers, int(i), packScalar(v))
	} else {
		a.values = slices.Insert(a.values, int(i), v)
	}
}

func (a *ArrayValue) remove(i int64) Value {
	v := a.get(i)
	if a.elem != nil {
		a.numbers = slices.Delete(a.numbers, int(i), int(i)+1)
	} else {
		a.values = slices.Delete(a.values, int(i), int(i)+1)
	}
	return v
}

func (a *ArrayValue) slice(lo, hi int64) *ArrayValue {
	if a.elem != nil {
		return &ArrayValue{elem: a.elem, numbers: append([]scalar(nil), a.numbers[lo:hi]...)}
	}
	return &ArrayValue{values: append([]Value(nil), a.values[lo:hi]...)}
}

func (a *ArrayValue) reverse() {
	if a.elem != nil {
		slices.Reverse(a.numbers)
	} else {
		slices.Reverse(a.values)
	}
}

func (a *ArrayValue) sort(less func(Value, Value) bool) {
	if a.elem != nil {
		work := append([]scalar(nil), a.numbers...)
		mergeSort(work, make([]scalar, len(work)), 0, len(work), func(x, y scalar) bool {
			return less(x.value(a.elem), y.value(a.elem))
		})
		a.numbers = work
	} else {
		work := append([]Value(nil), a.values...)
		mergeSort(work, make([]Value, len(work)), 0, len(work), less)
		a.values = work
	}
}
