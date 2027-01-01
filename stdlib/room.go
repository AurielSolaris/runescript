package stdlib

import "github.com/AurielSolaris/runescript/internal/types"

// RoomDatabase is an app-private Android SQLite handle.
var RoomDatabase = types.NewOpaque("room.Database")

func init() {
	p := &Package{Path: "rune:room", Qualifier: "room", NativeOnly: true, NoJavaScript: true,
		Types: map[string]*types.Type{"Database": RoomDatabase}}
	text, integer, void := types.StringT, types.Int, types.VoidT
	bindings := types.NewArray(text)
	p.add(
		fn("open", RoomDatabase, nil, text), fn("close", void, nil, RoomDatabase),
		fn("execute", void, nil, RoomDatabase, text, bindings),
		fn("query", types.NewArray(bindings), nil, RoomDatabase, text, bindings),
		fn("version", integer, nil, RoomDatabase), fn("setVersion", void, nil, RoomDatabase, integer),
		fn("transaction", void, nil, RoomDatabase, types.NewFunc(nil, void)),
	)
	register(p)
}
