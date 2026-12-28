//go:build runescript_ui_gl && cgo

package stdlib

/*
#cgo LDFLAGS: -ldl
#include "../libc/linux/ui_gl.h"
*/
import "C"

import (
	"runtime"
	"unsafe"
)

type uiGLWindow struct{ window *C.RuneUIWindow }

func init() { openUIDesktop = openUIOpenGL }

func openUIOpenGL(title string, width, height int) (uiDesktopSession, string) {
	runtime.LockOSThread()
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	var window *C.RuneUIWindow
	if message := C.rune_ui_open_gl(&window, name, C.int(width), C.int(height)); message != nil {
		runtime.UnlockOSThread()
		return nil, C.GoString(message)
	}
	return &uiGLWindow{window}, ""
}

func (window *uiGLWindow) frame(width, height int, pixels []byte) (string, string) {
	var event [64]C.char
	message := C.rune_ui_frame_gl(window.window, C.int(width), C.int(height),
		(*C.uint8_t)(unsafe.Pointer(&pixels[0])), &event[0])
	return C.GoString(&event[0]), C.GoString(message)
}

func (window *uiGLWindow) close() {
	C.rune_ui_close_gl(window.window)
	runtime.UnlockOSThread()
}
