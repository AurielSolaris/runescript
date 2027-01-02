package stdlib

import "github.com/AurielSolaris/runescript/internal/types"

// AndroidView is the checked handle for an Activity-owned native View.
var AndroidView = types.NewOpaque("android.View")

// AndroidTask identifies a queued Activity callback.
var AndroidTask = types.NewOpaque("android.Task")

// AndroidFont is a reusable native typeface loaded from an APK asset.
var AndroidFont = types.NewOpaque("android.Font")

func init() {
	p := &Package{Path: "rune:android", Qualifier: "android", NativeOnly: true, NoJavaScript: true,
		Types: map[string]*types.Type{"View": AndroidView, "Task": AndroidTask, "Font": AndroidFont}}
	view, text, integer, boolean, void := AndroidView, types.StringT, types.Int, types.BoolT, types.VoidT
	callback := types.NewFunc(nil, void)
	factory := types.NewFunc(nil, view)
	views := types.NewArray(view)
	keys := types.NewArray(text)
	keyedFactory := types.NewFunc([]*types.Type{text}, view)
	p.add(
		fn("column", view, nil, views), fn("row", view, nil, views), fn("box", view, nil, views),
		fn("scroll", view, nil, view), fn("fillHeight", view, nil, view), fn("keyedColumn", view, nil, keys, keyedFactory),
		fn("fillWidth", view, nil, view), fn("weightWidth", view, nil, view), fn("wrapWidth", view, nil, view),
		fn("scrollEnd", void, nil, view),
		fn("updateKeyedColumn", void, nil, view, keys, keyedFactory),
		fn("assetText", text, nil, text), fn("resourceString", text, nil, text, text), fn("sdkVersion", integer, nil),
		fn("text", view, nil, text), fn("button", view, nil, text, callback), fn("textField", view, nil, text),
		fn("writeText", void, nil, view, text), fn("readText", text, nil, view),
		fn("hint", view, nil, view, text), fn("hintColor", view, nil, view, integer),
		fn("allCaps", view, nil, view, boolean), fn("onClick", view, nil, view, text, callback),
		fn("visible", void, nil, view, boolean), fn("gravity", view, nil, view, integer),
		fn("minSize", view, nil, view, integer, integer), fn("maxTextWidth", view, nil, view, integer),
		fn("paddingEdges", view, nil, view, integer, integer, integer, integer),
		fn("systemBars", void, nil, integer, boolean), fn("imageResource", view, nil, text, text, integer),
		fn("onInput", view, nil, view, types.NewFunc([]*types.Type{text}, void)),
		fn("background", view, nil, view, integer), fn("foreground", view, nil, view, integer),
		fn("roundedBackground", view, nil, view, integer, integer, integer),
		fn("gradientBackground", view, nil, view, integer, integer),
		fn("fontSize", view, nil, view, integer), fn("padding", view, nil, view, integer),
		fn("loadFont", AndroidFont, nil, text), fn("font", view, nil, view, AndroidFont),
		fn("render", void, nil, view), fn("route", void, nil, text, factory),
		fn("navigate", void, nil, text), fn("back", boolean, nil), fn("currentRoute", text, nil),
		fn("refresh", void, nil), fn("root", void, nil, text), fn("copyText", void, nil, text),
		fn("pickFolder", void, nil, types.NewFunc([]*types.Type{text}, void)),
		fn("openDocumentFd", integer, nil, text, text), fn("closeDocumentFd", void, nil, integer),
		fn("get", text, nil, text, text), fn("put", void, nil, text, text), fn("remove", void, nil, text),
		fn("filesDir", text, nil),
		fn("after", AndroidTask, nil, integer, callback), fn("cancelTask", void, nil, AndroidTask),
		fn("log", void, nil, text), fn("finish", void, nil),
		fn("onResume", void, nil, callback), fn("onPause", void, nil, callback), fn("onDestroy", void, nil, callback),
	)
	register(p)
}
