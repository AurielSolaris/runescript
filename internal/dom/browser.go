package dom

import (
	"strings"

	"github.com/AurielSolaris/runescript/internal/types"
)

// Browser objects have nominal identity and no application-defined fields.
var ElementRef = types.NewOpaque("ElementRef")

var Events = map[string]*types.Type{
	"CustomEvent": types.NewOpaque("CustomEvent"),
	"UIEvent":     types.NewOpaque("UIEvent"), "TouchEvent": types.NewOpaque("TouchEvent"),
	"DragEvent": types.NewOpaque("DragEvent"), "ClipboardEvent": types.NewOpaque("ClipboardEvent"),
	"AnimationEvent": types.NewOpaque("AnimationEvent"), "TransitionEvent": types.NewOpaque("TransitionEvent"),
	"ErrorEvent": types.NewOpaque("ErrorEvent"),
	"Event":      types.NewOpaque("Event"), "InputEvent": types.NewOpaque("InputEvent"),
	"KeyboardEvent": types.NewOpaque("KeyboardEvent"), "MouseEvent": types.NewOpaque("MouseEvent"),
	"PointerEvent": types.NewOpaque("PointerEvent"), "WheelEvent": types.NewOpaque("WheelEvent"),
	"FocusEvent": types.NewOpaque("FocusEvent"), "SubmitEvent": types.NewOpaque("SubmitEvent"),
}

func EventType(attr string) *types.Type {
	attr, _, _ = strings.Cut(attr, ".")
	if strings.HasPrefix(attr, "on:") {
		return Events["CustomEvent"]
	}
	switch attr {
	case "oncopy", "onpaste", "oncut":
		return Events["ClipboardEvent"]
	case "onerror":
		return Events["ErrorEvent"]
	case "ondrop":
		return Events["DragEvent"]
	case "oninput", "onbeforeinput", "onchange":
		return Events["InputEvent"]
	case "onkeydown", "onkeyup", "onkeypress":
		return Events["KeyboardEvent"]
	case "onfocus", "onblur", "onfocusin", "onfocusout":
		return Events["FocusEvent"]
	case "onsubmit":
		return Events["SubmitEvent"]
	case "onwheel":
		return Events["WheelEvent"]
	case "onclick", "onauxclick", "ondblclick", "oncontextmenu":
		return Events["MouseEvent"]
	}
	for _, name := range []string{"Touch", "Drag", "Animation", "Transition"} {
		if strings.HasPrefix(attr, "on"+strings.ToLower(name)) {
			return Events[name+"Event"]
		}
	}
	if strings.HasPrefix(attr, "onpointer") {
		return Events["PointerEvent"]
	}
	if strings.HasPrefix(attr, "onmouse") {
		return Events["MouseEvent"]
	}
	return Events["Event"]
}

func Handler(attr string, t *types.Type) bool {
	if t.Kind != types.Func || t.Result.Kind != types.Void || len(t.Params) > 1 {
		return false
	}
	if len(t.Params) == 0 {
		return true
	}
	want, p := EventType(attr), t.Params[0]
	if p == want || p == Events["Event"] {
		return true
	}
	switch want.Name {
	case "MouseEvent", "PointerEvent", "WheelEvent", "DragEvent":
		return p == Events["MouseEvent"] || p == Events["UIEvent"]
	case "KeyboardEvent", "TouchEvent", "InputEvent", "FocusEvent":
		return p == Events["UIEvent"]
	}
	return false
}

func EventField(t *types.Type, name string) *types.Type {
	if Events[t.Name] != t {
		return nil
	}
	switch name {
	case "type":
		return types.StringT
	case "defaultPrevented", "cancelable", "bubbles":
		return types.BoolT
	case "timeStamp":
		return types.Float64
	case "target", "currentTarget":
		return types.ElementT
	}
	switch t.Name {
	case "CustomEvent":
		if name == "detail" {
			return types.StringT
		}
	case "TouchEvent":
		if name == "touchCount" || name == "changedTouchCount" {
			return types.Int
		}
	case "ClipboardEvent":
		if name == "text" {
			return types.StringT
		}
	case "ErrorEvent":
		if name == "message" || name == "filename" {
			return types.StringT
		}
	case "AnimationEvent", "TransitionEvent":
		if name == "elapsedTime" {
			return types.Float64
		}
		if name == "pseudoElement" || (name == "animationName" && t.Name == "AnimationEvent") || (name == "propertyName" && t.Name == "TransitionEvent") {
			return types.StringT
		}
	case "InputEvent":
		switch name {
		case "value":
			return types.StringT
		case "checked":
			return types.BoolT
		case "selectionStart", "selectionEnd":
			return types.Int
		}
	case "KeyboardEvent":
		switch name {
		case "key", "code":
			return types.StringT
		case "repeat", "isComposing":
			return types.BoolT
		}
	case "PointerEvent":
		switch name {
		case "pointerId":
			return types.Int
		case "pointerType":
			return types.StringT
		case "pressure":
			return types.Float64
		}
	case "WheelEvent":
		switch name {
		case "deltaX", "deltaY", "deltaZ":
			return types.Float64
		}
	}
	switch t.Name {
	case "MouseEvent", "PointerEvent", "WheelEvent", "DragEvent":
		switch name {
		case "clientX", "clientY", "pageX", "pageY", "screenX", "screenY":
			return types.Float64
		case "button", "buttons":
			return types.Int
		}
		fallthrough
	case "KeyboardEvent", "TouchEvent":
		switch name {
		case "altKey", "ctrlKey", "metaKey", "shiftKey":
			return types.BoolT
		}
	}
	return nil
}

// BrowserSignature is shared by type checking and IR verification.
func BrowserSignature(name string, recv *types.Type) *types.Type {
	s, v, b := types.StringT, types.VoidT, types.BoolT
	fn := func(result *types.Type, args ...*types.Type) *types.Type { return types.NewFunc(args, result) }
	if recv != nil {
		if Collection(recv) != "" {
			return collectionMethod(recv, name)
		}
		if recv == ElementRef {
			switch name {
			case "ready":
				return fn(b, recv)
			case "get":
				return fn(types.ElementT, recv)
			}
		}
		if Events[recv.Name] == recv {
			switch name {
			case "preventDefault", "stopPropagation", "stopImmediatePropagation":
				return fn(v, recv)
			}
		}
		if recv == types.ElementT {
			switch name {
			case "focus", "blur", "click", "scrollIntoView":
				return fn(v, recv)
			case "setPointerCapture", "releasePointerCapture":
				return fn(v, recv, types.Int)
			}
		}
		return nil
	}
	component := fn(types.ElementT)
	switch name {
	case "windowWidth", "windowHeight", "historyLength":
		return fn(types.Int)
	case "windowPixelRatio", "windowScrollX", "windowScrollY":
		return fn(types.Float64)
	case "windowURL", "documentTitle":
		return fn(s)
	case "windowScrollTo":
		return fn(v, types.Int, types.Int)
	case "windowOnResize", "windowOnScroll", "documentOnVisibility", "historyOnPop":
		return fn(fn(v), fn(v))
	case "documentSetTitle", "historyPush", "historyReplace", "storageRemove", "storageSessionRemove":
		return fn(v, s)
	case "documentHidden", "clipboardAvailable":
		return fn(b)
	case "documentExists", "storageHas", "storageSessionHas", "domHasSlot":
		return fn(b, s)
	case "documentQuery", "domSlot":
		return fn(types.ElementT, s)
	case "historyGo":
		return fn(v, types.Int)
	case "historyBack", "historyForward":
		return fn(v)
	case "storageGet", "storageSessionGet", "domContext":
		return fn(s, s, s)
	case "storageSet", "storageSessionSet", "domProvide":
		return fn(v, s, s)
	case "clipboardReadText":
		return fn(v, fn(v, b, s))
	case "clipboardWriteText":
		return fn(v, s, fn(v, b, s))
	case "domProvideSignal":
		return fn(v, s, types.NewSignal(s))
	case "domCompose":
		return fn(types.ElementT, component, fn(v))
	case "domChild":
		return fn(v, component)
	case "domNamed":
		return fn(v, s, component)
	case "domChildren":
		return fn(types.ElementT)
	case "domDispatch":
		return fn(b, types.ElementT, s, s)
	case "domInterval", "domTimeout":
		return fn(fn(v), types.Int, fn(v))
	case "domFrame":
		return fn(fn(v), fn(v, types.Float64))
	case "domRef":
		return fn(ElementRef)
	case "domFocus", "domScroll", "domUnmount":
		return fn(b, s)
	case "domMount", "domDestroy", "domEffect", "domCleanup", "domUpdate", "domBatch", "domUntrack", "domNextTick":
		return fn(v, fn(v))
	case "routerRoute":
		return fn(v, s, component)
	case "routerFallback":
		return fn(v, component)
	case "routerMount":
		return fn(v, s, s)
	case "routerNavigate", "routerReplace":
		return fn(v, s)
	case "routerParam", "routerQuery":
		return fn(s, s)
	case "routerPath":
		return fn(s)
	case "routerStop":
		return fn(v)
	}
	return nil
}
