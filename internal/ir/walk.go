package ir

import "fmt"

// WalkAction determines whether Walk visits a node's children.
type WalkAction uint8

const (
	WalkChildren WalkAction = iota
	WalkSkip
	WalkStop
)

// Walk visits a statement, expression, or template node before its children.
// It returns false if the visitor stops the walk. It walks syntax, not the
// call graph: function declarations, references, calls, and lambdas do not
// enter a function body. A caller can walk Func.Body separately.
func Walk(root any, visit func(any) WalkAction) bool {
	return walker(visit).node(root)
}

type walker func(any) WalkAction

func walkEach[T any](w walker, nodes []T) bool {
	for _, n := range nodes {
		if !w.node(n) {
			return false
		}
	}
	return true
}

func (w walker) node(node any) bool {
	if block, ok := node.(*Block); node == nil || ok && block == nil {
		return true
	}
	switch w(node) {
	case WalkSkip:
		return true
	case WalkStop:
		return false
	}

	switch n := node.(type) {
	case *FuncStmt, *ConstructorReturn, *Break, *Continue,
		*Null, *IntConst, *FloatConst, *StringConst, *BoolConst, *CharConst, *Load, *IndexOld,
		*FuncRef, *Lambda, *TText:
		return true
	case *Block:
		return walkEach(w, n.Stmts)
	case *Decl:
		return w.node(n.Init)
	case *Assign:
		return w.node(n.Value)
	case *Eval:
		return w.node(n.X)
	case *IndexSet:
		return w.node(n.X) && w.node(n.I) && w.node(n.Value)
	case *ObjectSet:
		return w.node(n.X) && w.node(n.Value)
	case *Return:
		return w.node(n.Value)
	case *ConstructorBody:
		return w.node(n.Body)
	case *If:
		return w.node(n.Cond) && w.node(n.Then) && w.node(n.Else)
	case *While:
		return w.node(n.Cond) && w.node(n.Body)
	case *For:
		return w.node(n.Init) && w.node(n.Cond) && w.node(n.Post) && w.node(n.Body)
	case *Throw:
		return w.node(n.X)
	case *Try:
		if !w.node(n.Body) {
			return false
		}
		for _, c := range n.Catches {
			if !w.node(c.Body) {
				return false
			}
		}
		return w.node(n.Finally)
	case *IsNull:
		return w.node(n.X)
	case *RequireValue:
		return w.node(n.X)
	case *StructLit:
		for _, field := range n.Inits {
			if !w.node(field.Value) {
				return false
			}
		}
		return true
	case *GetField:
		return w.node(n.X)
	case *ObjectGet:
		return w.node(n.X)
	case *ObjectNew:
		return walkEach(w, n.Fields)
	case *WithField:
		return w.node(n.X) && w.node(n.Value)
	case *SetLit:
		return walkEach(w, n.Elems)
	case *SetCall:
		return w.node(n.X) && w.node(n.Value)
	case *ArrayLit:
		return walkEach(w, n.Elems)
	case *Index:
		return w.node(n.X) && w.node(n.I)
	case *ArrayLen:
		return w.node(n.X)
	case *ArrayPush:
		return w.node(n.X) && w.node(n.V)
	case *ArrayPop:
		return w.node(n.X)
	case *ArrayCall:
		return w.node(n.X) && walkEach(w, n.Args)
	case *Neg:
		return w.node(n.X)
	case *InlineAsm:
		return walkEach(w, n.Inputs)
	case *Convert:
		return w.node(n.X)
	case *NewError:
		return w.node(n.Message) && w.node(n.ID)
	case *FloatTest:
		return w.node(n.X)
	case *Field:
		return w.node(n.X)
	case *Arith:
		return w.node(n.X) && w.node(n.Y)
	case *Bits:
		return w.node(n.X) && w.node(n.Y)
	case *Complement:
		return w.node(n.X)
	case *Shift:
		return w.node(n.X) && w.node(n.Count)
	case *Concat:
		return walkEach(w, n.Parts)
	case *Compare:
		return w.node(n.X) && w.node(n.Y)
	case *Logic:
		return w.node(n.X) && w.node(n.Y)
	case *Not:
		return w.node(n.X)
	case *StaticGet:
		return true
	case *StaticSet:
		return w.node(n.Value)
	case *BoundMethod:
		return w.node(n.Receiver)
	case *CallFunc:
		return walkEach(w, n.Args)
	case *CallValue:
		return w.node(n.Callee) && walkEach(w, n.Args)
	case *CallNative:
		return walkEach(w, n.Args)
	case *CallExtern:
		return walkEach(w, n.Args)
	case *Template:
		return w.node(n.Root)
	case *NewSignal:
		return w.node(n.Init)
	case *SignalGet:
		return w.node(n.X)
	case *SignalSet:
		return w.node(n.X) && w.node(n.Value)
	case *BrowserCall:
		return walkEach(w, n.Args)
	case *RenderApp:
		return w.node(n.Component) && w.node(n.Selector)
	case *Trace:
		return walkEach(w, n.Args)
	case *TElement:
		if e := n.Component; e != nil {
			return w.node(e)
		}
		for _, a := range n.Attrs {
			if !w.node(a.Value) {
				return false
			}
		}
		return walkEach(w, n.Children)
	case *TInterp:
		return w.node(n.X)
	case *TIf:
		if !walkEach(w, n.Conds) {
			return false
		}
		for _, branch := range n.Branches {
			if !walkEach(w, branch) {
				return false
			}
		}
		return walkEach(w, n.Else)
	case *TForEach:
		return w.node(n.X) && (n.Key == nil || w.node(n.Key)) && walkEach(w, n.Body)
	default:
		panic(fmt.Sprintf("ir walk: unknown node %T", node))
	}
}
