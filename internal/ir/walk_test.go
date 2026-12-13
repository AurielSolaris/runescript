package ir

import (
	"slices"
	"testing"
)

func TestWalkScopeAndControl(t *testing.T) {
	hidden := &Func{Body: &Block{Stmts: []Stmt{&Return{Value: &IntConst{Value: 99}}}}}
	root := &Block{Stmts: []Stmt{
		&FuncStmt{Func: hidden},
		&Eval{X: &CallValue{Callee: &Lambda{Func: hidden}, Args: []Expr{&IntConst{Value: 1}}}},
		&Eval{X: &Index{X: &IntConst{Value: 98}, I: &IntConst{Value: 98}}},
		&Eval{X: &Template{Root: &TElement{
			Attrs:    []*TAttr{{Value: &IntConst{Value: 2}}},
			Children: []TNode{&TInterp{X: &IntConst{Value: 3}}},
		}}},
		&Try{Body: &Block{}, Finally: &Block{Stmts: []Stmt{&Eval{X: &IntConst{Value: 4}}}}},
		&Return{Value: &IntConst{Value: 5}},
	}}
	var seen []int64
	complete := Walk(root, func(node any) WalkAction {
		switch n := node.(type) {
		case *Index:
			return WalkSkip
		case *IntConst:
			seen = append(seen, n.Value)
			if n.Value == 4 {
				return WalkStop
			}
		}
		return WalkChildren
	})
	if complete || !slices.Equal(seen, []int64{1, 2, 3, 4}) {
		t.Fatalf("complete = %v, visited literals = %v", complete, seen)
	}
}
