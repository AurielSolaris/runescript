package stdlib

import "github.com/AurielSolaris/runescript/internal/types"

func init() {
	p := &Package{Path: "rune:jni", Qualifier: "jni", NativeOnly: true, NoJavaScript: true}
	text, long := types.StringT, types.Int64
	p.add(
		fn("callLong", long, nil, text, long, long),
		fn("callString", text, nil, text, text),
		fn("callLongString", long, nil, text, long, text),
		fn("callStringLong", text, nil, text, long),
	)
	register(p)
}
