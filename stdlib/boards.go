package stdlib

import (
	"fmt"
	"math/big"

	"github.com/AurielSolaris/runescript/internal/boards"
	"github.com/AurielSolaris/runescript/internal/types"
)

func init() {
	b := &Package{Path: "boards", Qualifier: "boards", NoJavaScript: true}
	b.add(
		boardOnly("compile", types.VoidT, types.StringT),
		boardOnly("isTarget", types.BoolT, types.StringT),
		boardOnly("spin", types.VoidT, types.Uint),
		fn("supported", types.BoolT, func(args []any) any {
			_, ok := boards.Lookup(args[0].(string))
			return ok
		}, types.StringT),
		boardProperty("name", types.StringT, func(b boards.Board) any { return b.Name }),
		boardProperty("architecture", types.StringT, func(b boards.Board) any { return b.CPU }),
		boardProperty("targetTriple", types.StringT, func(b boards.Board) any { return b.Triple }),
		boardProperty("sramBytes", types.Int, func(b boards.Board) any { return int64(b.SRAMBytes) }),
		boardProperty("logicMillivolts", types.Int, func(b boards.Board) any { return int64(b.LogicMillivolts) }),
		boardProperty("fiveVoltTolerant", types.BoolT, func(b boards.Board) any { return b.FiveVoltTolerant }),
		fn("gpioSupports", types.BoolT, func(args []any) any {
			b := boardByID(args[0].(string))
			pin, ok := b.Pin(int(args[1].(int64)))
			return ok && pin.Supports(boards.Mode(args[2].(int64)))
		}, types.StringT, types.Int, types.Int),
	)
	register(b)

	g := &Package{Path: "gpio", Qualifier: "gpio", NoJavaScript: true}
	g.add(
		boardOnly("led", types.Int),
		boardOnly("autoconf", types.VoidT),
		boardOnly("configure", types.VoidT, types.Int, types.Int),
		boardOnly("write", types.VoidT, types.Int, types.BoolT),
		boardOnly("read", types.BoolT, types.Int),
	)
	g.Consts["input"] = Const{Int: big.NewInt(int64(boards.Input))}
	g.Consts["output"] = Const{Int: big.NewInt(int64(boards.Output))}
	g.Consts["pullUp"] = Const{Int: big.NewInt(int64(boards.PullUp))}
	g.Consts["pullDown"] = Const{Int: big.NewInt(int64(boards.PullDown))}
	register(g)
}

func boardProperty(name string, result *types.Type, get func(boards.Board) any) *Func {
	return fn(name, result, func(args []any) any {
		return get(boardByID(args[0].(string)))
	}, types.StringT)
}

func boardByID(id string) boards.Board {
	b, ok := boards.Lookup(id)
	if !ok {
		panic(Fault{Type: "ArgumentError", Message: fmt.Sprintf("unknown board %q", id)})
	}
	return b
}

func boardOnly(name string, result *types.Type, params ...*types.Type) *Func {
	f := fn(name, result, func([]any) any {
		panic(Fault{Type: "Error", Message: "requires a board build"})
	}, params...)
	f.BoardOnly = true
	return f
}
