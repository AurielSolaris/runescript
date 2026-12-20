// Package abi describes the shared runtime contract of the NASM backends.
package abi

import (
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/types"
)

const HostMarker = "; RuneScript requires native_runtime.c\n"
const GraphicsMarker = "; RuneScript requires system raylib\n"

// Keep these IDs in sync with the native runtime's operation enum.
const (
	HostConcat = iota
	HostCompare
	HostArgs
	HostPrefix
	HostError
	HostOpen
	HostReadInput
	HostReadFile
	HostWrite
	HostClose
	HostIndex
	HostParseSigned
	HostArrayNew
	HostArrayPush
	HostArraySet
	HostStringLen
	HostRuneCount
	HostStringIndex
	HostStringLastIndex
	HostStringCount
	HostStringSuffix
	HostStringFields
	HostStringJoin
	HostStringReplace
	HostStringSlice
	HostFormatValue
	HostJSONParse
	HostJSONStringify
	HostJSONLength
	HostJSONItems
	HostJSONGet
	HostJSONInt
	HostJSONFloat
	HostJSONBool
	HostTimeNow
	HostTimeNano
	HostTimeMilli
	HostTimeSleep
	HostTimeLast
	HostParseFloat
	HostSetNew
	HostSetAppend
	HostSetContains
	HostGraphicsRGBA
	HostGraphicsVector
	HostGraphicsOpen
	HostGraphicsClose
	HostGraphicsShouldClose
	HostGraphicsSetFPS
	HostGraphicsDeltaTime
	HostGraphicsBegin
	HostGraphicsEnd
	HostGraphicsClear
	HostGraphicsRectangle
	HostGraphicsCircle
	HostGraphicsLine
	HostGraphicsText
	HostGraphicsKeyDown
	HostGraphicsMousePosition
	HostGraphicsMousePressed
	HostGraphicsMouseDown
)

func UsesGraphics(op int) bool {
	return op >= HostGraphicsRGBA && op <= HostGraphicsMouseDown
}

var HostFunctions = map[string]int{
	"time.now": HostTimeNow, "time.nowNanoSec": HostTimeNano, "time.nowMilliSec": HostTimeMilli,
	"time.sleep": HostTimeSleep, "time.last": HostTimeLast,
	"process.args": HostArgs, "string.hasPrefix": HostPrefix, "io.error": HostError,
	"io.streamOpen": HostOpen, "io.streamReadInput": HostReadInput, "io.streamReadFile": HostReadFile,
	"io.streamWrite": HostWrite, "io.streamClose": HostClose,
	"string.len": HostStringLen, "string.runeCount": HostRuneCount,
	"string.index": HostStringIndex, "string.lastIndex": HostStringLastIndex,
	"string.count": HostStringCount, "string.hasSuffix": HostStringSuffix,
	"string.fields": HostStringFields, "string.join": HostStringJoin,
	"string.replaceAll": HostStringReplace, "string.slice": HostStringSlice,
	"json.parse": HostJSONParse, "json.stringify": HostJSONStringify,
	"json.length": HostJSONLength, "json.items": HostJSONItems,
	"json.get": HostJSONGet, "json.asInt": HostJSONInt,
	"json.asFloat": HostJSONFloat, "json.asBool": HostJSONBool,
	"rune.gfx.rgba": HostGraphicsRGBA, "rune.gfx.vector": HostGraphicsVector,
	"rune.gfx.openWindow": HostGraphicsOpen, "rune.gfx.closeWindow": HostGraphicsClose,
	"rune.gfx.shouldClose": HostGraphicsShouldClose, "rune.gfx.setFPS": HostGraphicsSetFPS,
	"rune.gfx.deltaTime": HostGraphicsDeltaTime, "rune.gfx.beginFrame": HostGraphicsBegin,
	"rune.gfx.endFrame": HostGraphicsEnd, "rune.gfx.clear": HostGraphicsClear,
	"rune.gfx.rectangle": HostGraphicsRectangle, "rune.gfx.circle": HostGraphicsCircle,
	"rune.gfx.line": HostGraphicsLine, "rune.gfx.text": HostGraphicsText,
	"rune.gfx.keyDown": HostGraphicsKeyDown, "rune.gfx.mousePosition": HostGraphicsMousePosition,
	"rune.gfx.mousePressed": HostGraphicsMousePressed, "rune.gfx.mouseDown": HostGraphicsMouseDown,
}

func Reference(t *types.Type) bool {
	switch t.Kind {
	case types.String, types.Error, types.Func, types.Struct, types.Class, types.Set:
		return true
	case types.Opaque:
		return t.Name == "io.Reader" || t.Name == "json.Value"
	case types.Array:
		return SlotArray(t) || (t.Elem.Kind == types.Unsigned && t.Elem.Bits == 8)
	}
	return false
}

// Must match the array layouts in native_runtime.c.
const (
	ArrayWord = iota
	ArrayReference
	ArraySigned32
	ArrayUnsigned32
	ArrayAdaptive64
)

func ArrayLayout(elem *types.Type) int {
	switch elem.Kind {
	case types.Signed:
		if types.IntBits(elem) == 64 {
			return ArrayAdaptive64
		}
		return ArraySigned32
	case types.Unsigned:
		return ArrayUnsigned32
	}
	if Reference(elem) {
		return ArrayReference
	}
	return ArrayWord
}

func SlotArray(t *types.Type) bool {
	if t.Kind != types.Array {
		return false
	}
	elem := t.Elem
	if elem.Kind == types.Unsigned && elem.Bits == 8 {
		return false // binary streams use packed byte arrays
	}
	return Scalar(elem) || elem.Kind == types.String ||
		(elem.Kind == types.Opaque && elem.Name == "json.Value")
}

// SetLayout must match the native runtime layouts. The rest of the
// native ABI still determines which scalar types can be emitted.
func SetLayout(t *types.Type) int {
	switch t.Kind {
	case types.String:
		return 1
	case types.Float:
		return 2
	default:
		return 0
	}
}

func Supported(t *types.Type) bool { return Scalar(t) || Reference(t) }

func Scalar(t *types.Type) bool {
	return t.Kind == types.Signed || t.Kind == types.Bool || t.Kind == types.Float ||
		(t.Kind == types.Unsigned && types.IntBits(t) <= 32)
}

// ErrorKind is stored with source diagnostics for typed native catches.
func ErrorKind(code diagnostics.Code) int {
	switch code {
	case diagnostics.RunOverflow, diagnostics.RunDivideByZero, diagnostics.RunIndex, diagnostics.RunConversion:
		return 1
	case diagnostics.RunNullValue:
		return 2
	default:
		return 0
	}
}

// TraceKind identifies the payload representation passed to rs_trace_value.
func TraceKind(t *types.Type) int {
	switch t.Kind {
	case types.Bool:
		return -2
	case types.String:
		return 0
	case types.Float:
		if t.Bits == 32 {
			return 32
		}
		return 64
	default:
		return -1
	}
}
