package stdlib

import (
	"strings"
	"sync"

	"github.com/AurielSolaris/runescript/internal/types"
)

type uiDesktopSession interface {
	frame(int, int, []byte) (string, string)
	close()
}

var openUIDesktop func(string, int, int) (uiDesktopSession, string)
var uiDesktopWindow sync.Mutex

func uiDesktopError(message string) {
	panic(Fault{Type: "Error", Message: message})
}

func (e *Env) uiDesktopFrame(args []any) string {
	title, width, height, pixels := str(args[0]), args[1].(int64), args[2].(int64), args[3].([]byte)
	if width <= 0 || height <= 0 || width > 4096 || height > 4096 || width*height*4 != int64(len(pixels)) {
		argFault("invalid RGBA frame dimensions or byte count")
	}
	if strings.ContainsRune(title, 0) {
		argFault("a window title cannot contain a zero byte")
	}
	if e.uiWindow == nil {
		if openUIDesktop == nil {
			uiDesktopError("the OpenGL desktop adapter requires a Linux build with cgo and runescript_ui_gl")
		}
		if !uiDesktopWindow.TryLock() {
			uiDesktopError("another RuneScript program owns the OpenGL window")
		}
		window, message := openUIDesktop(title, int(width), int(height))
		if message != "" {
			uiDesktopWindow.Unlock()
			uiDesktopError(message)
		}
		e.uiWindow = window
	}
	event, message := e.uiWindow.frame(int(width), int(height), pixels)
	if message != "" || event == "close" {
		e.CloseUIDesktop()
	}
	if message != "" {
		uiDesktopError(message)
	}
	return event
}

// CloseUIDesktop releases the window and the thread bound to its GL context.
func (e *Env) CloseUIDesktop() {
	if e.uiWindow != nil {
		e.uiWindow.close()
		e.uiWindow = nil
		uiDesktopWindow.Unlock()
	}
}

func init() {
	p := &Package{Path: "rune:ui/desktop", Qualifier: "desktop", NativeOnly: true, NoJavaScript: true}
	args := []*types.Type{types.StringT, types.Int, types.Int, types.NewArray(types.Uint8)}
	p.add(
		envFn("frame", types.StringT, func(e *Env, args []any) any {
			return e.uiDesktopFrame(args)
		}, args...),
		envFn("show", types.VoidT, func(e *Env, args []any) any {
			if e.uiWindow != nil {
				uiDesktopError("an OpenGL window is already open")
			}
			for e.uiDesktopFrame(args) != "close" {
			}
			return nil
		}, args...),
		envFn("close", types.VoidT, func(e *Env, _ []any) any {
			e.CloseUIDesktop()
			return nil
		}),
	)
	register(p)
}
