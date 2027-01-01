// Package abi describes the shared runtime contract of the NASM backends.
package abi

import (
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/types"
)

const HostMarker = "; RuneScript requires native_runtime.c\n"
const GraphicsMarker = "; RuneScript requires system raylib\n"
const UIDesktopMarker = "; RuneScript requires the OpenGL desktop presenter\n"
const MatrixMarker = "; RuneScript requires native matrix support\n"
const CryptoMarker = "; RuneScript requires system libcrypto\n"
const AsyncMarker = "; RuneScript requires native async support\n"
const AsyncDefine = "%define RS_ASYNC\n"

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
	HostThrow
	HostArrayPop
	HostArrayInsert
	HostArrayRemove
	HostArraySlice
	HostArrayReverse
	HostArraySearch
	HostArrayReplace
	HostStaticPrepare
	HostStaticRead
	HostStaticWrite
	HostStaticReset
	HostEqual
	HostObjectNew
	HostNewError
	HostErrorField
	HostFormatStruct
	HostStringCut
	HostStringBuilder
	HostStringWrite
	HostStringBuilt
	HostStringBuiltLen
	HostStringBuilderReset
	HostStringReplacer
	HostStringReplaceWith
	HostStringBytes
	HostCryptoRandomBytes
	HostCryptoRandomText
	HostCryptoSHA256
	HostCryptoSHA512
	HostCryptoHMAC
	HostCryptoVerifyHMAC
	HostCryptoSeal
	HostCryptoOpen
	HostStreamCommonPrefix
	HostStreamCountByte
	HostMatrixZeros
	HostMatrixIdentity
	HostMatrixRows
	HostMatrixCols
	HostMatrixAdd
	HostMatrixSub
	HostMatrixScale
	HostMatrixMul
	HostMatrixMulVec
	HostMatrixTranspose
	HostMatrixDet
	HostMatrixInverse
	HostMatrixSolve
	HostMatrixFormat
	HostMatrixAdd32
	HostMatrixSub32
	HostMatrixScale32
	HostMatrixMul32
	HostMatrixMulVec32
	HostSIMDAdd32
	HostSIMDSub32
	HostSIMDMul32
	HostSIMDDiv32
	HostSIMDEq32
	HostSIMDLt32
	HostSIMDDot32
	HostSIMDSum32
	HostSIMDMin32
	HostSIMDMax32
	HostSIMDShuffle32
	HostSIMDExp32
	HostSIMDExpApprox32
	HostSIMDAdd64
	HostSIMDSub64
	HostSIMDMul64
	HostSIMDDiv64
	HostSIMDEq64
	HostSIMDLt64
	HostSIMDDot64
	HostSIMDSum64
	HostSIMDMin64
	HostSIMDMax64
	HostSIMDShuffle64
	HostSIMDExp64
	HostSIMDExpApprox64
	HostUIDesktopShow
	HostUIDesktopFrame
	HostUIDesktopClose
	HostAsyncSpawn
	HostAsyncAfter
	HostAsyncAwait
)

func UsesUIDesktop(op int) bool {
	return op >= HostUIDesktopShow && op <= HostUIDesktopClose
}

func UsesGraphics(op int) bool {
	return op >= HostGraphicsRGBA && op <= HostGraphicsMouseDown
}

func UsesCrypto(op int) bool {
	return op >= HostCryptoRandomBytes && op <= HostCryptoOpen
}

// UsesMatrix reports use of the native float-array runtime and its fault sites.
func UsesMatrix(op int) bool {
	return op >= HostMatrixZeros && op <= HostSIMDExpApprox64
}

var HostFunctions = map[string]int{
	"async.spawn":           HostAsyncSpawn,
	"async.after":           HostAsyncAfter,
	"async.await":           HostAsyncAwait,
	"rune:ui/desktop.show":  HostUIDesktopShow,
	"rune:ui/desktop.frame": HostUIDesktopFrame,
	"rune:ui/desktop.close": HostUIDesktopClose,
	"matrix.zeros":          HostMatrixZeros,
	"matrix.identity":       HostMatrixIdentity,
	"matrix.rows":           HostMatrixRows,
	"matrix.cols":           HostMatrixCols,
	"matrix.add":            HostMatrixAdd,
	"matrix.sub":            HostMatrixSub,
	"matrix.scale":          HostMatrixScale,
	"matrix.mul":            HostMatrixMul,
	"matrix.mulVec":         HostMatrixMulVec,
	"matrix.transpose":      HostMatrixTranspose,
	"matrix.det":            HostMatrixDet,
	"matrix.inverse":        HostMatrixInverse,
	"matrix.solve":          HostMatrixSolve,
	"matrix.format":         HostMatrixFormat,

	"matrix.zeros32":     HostMatrixZeros,
	"matrix.identity32":  HostMatrixIdentity,
	"matrix.rows32":      HostMatrixRows,
	"matrix.cols32":      HostMatrixCols,
	"matrix.transpose32": HostMatrixTranspose,
	"matrix.add32":       HostMatrixAdd32,
	"matrix.sub32":       HostMatrixSub32,
	"matrix.scale32":     HostMatrixScale32,
	"matrix.mul32":       HostMatrixMul32,
	"matrix.mulVec32":    HostMatrixMulVec32,

	"simd.add32":       HostSIMDAdd32,
	"simd.sub32":       HostSIMDSub32,
	"simd.mul32":       HostSIMDMul32,
	"simd.div32":       HostSIMDDiv32,
	"simd.eq32":        HostSIMDEq32,
	"simd.lt32":        HostSIMDLt32,
	"simd.dot32":       HostSIMDDot32,
	"simd.sum32":       HostSIMDSum32,
	"simd.min32":       HostSIMDMin32,
	"simd.max32":       HostSIMDMax32,
	"simd.shuffle32":   HostSIMDShuffle32,
	"simd.exp32":       HostSIMDExp32,
	"simd.expApprox32": HostSIMDExpApprox32,
	"simd.add64":       HostSIMDAdd64,
	"simd.sub64":       HostSIMDSub64,
	"simd.mul64":       HostSIMDMul64,
	"simd.div64":       HostSIMDDiv64,
	"simd.eq64":        HostSIMDEq64,
	"simd.lt64":        HostSIMDLt64,
	"simd.dot64":       HostSIMDDot64,
	"simd.sum64":       HostSIMDSum64,
	"simd.min64":       HostSIMDMin64,
	"simd.max64":       HostSIMDMax64,
	"simd.shuffle64":   HostSIMDShuffle64,
	"simd.exp64":       HostSIMDExp64,
	"simd.expApprox64": HostSIMDExpApprox64,

	"time.now": HostTimeNow, "time.nowNanoSec": HostTimeNano, "time.nowMilliSec": HostTimeMilli,
	"time.sleep": HostTimeSleep, "time.last": HostTimeLast,
	"process.args": HostArgs, "string.hasPrefix": HostPrefix, "io.error": HostError,
	"io.streamOpen": HostOpen, "io.streamReadInput": HostReadInput, "io.streamReadFile": HostReadFile,
	"io.streamWrite": HostWrite, "io.streamClose": HostClose,
	"io.streamCommonPrefix": HostStreamCommonPrefix, "io.streamCountByte": HostStreamCountByte,
	"string.len": HostStringLen, "string.runeCount": HostRuneCount,
	"string.index": HostStringIndex, "string.lastIndex": HostStringLastIndex,
	"string.count": HostStringCount, "string.hasSuffix": HostStringSuffix,
	"string.fields": HostStringFields, "string.join": HostStringJoin,
	"string.replaceAll": HostStringReplace, "string.slice": HostStringSlice,
	"string.cut": HostStringCut, "string.builder": HostStringBuilder,
	"string.writeString": HostStringWrite, "string.builderString": HostStringBuilt,
	"string.builderLen": HostStringBuiltLen, "string.resetBuilder": HostStringBuilderReset,
	"string.replacer": HostStringReplacer, "string.replaceWith": HostStringReplaceWith,
	"string.bytes":       HostStringBytes,
	"crypto.randomBytes": HostCryptoRandomBytes, "crypto.randomText": HostCryptoRandomText,
	"crypto.sha256": HostCryptoSHA256, "crypto.sha512": HostCryptoSHA512,
	"crypto.hmacSha256": HostCryptoHMAC, "crypto.verifyHmacSha256": HostCryptoVerifyHMAC,
	"crypto.aesGcmSeal": HostCryptoSeal, "crypto.aesGcmOpen": HostCryptoOpen,
	"json.parse": HostJSONParse, "json.stringify": HostJSONStringify,
	"json.length": HostJSONLength, "json.items": HostJSONItems,
	"json.get": HostJSONGet, "json.asInt": HostJSONInt,
	"json.asFloat": HostJSONFloat, "json.asBool": HostJSONBool,
	"rune:gfx.rgba": HostGraphicsRGBA, "rune:gfx.vector": HostGraphicsVector,
	"rune:gfx.openWindow": HostGraphicsOpen, "rune:gfx.closeWindow": HostGraphicsClose,
	"rune:gfx.shouldClose": HostGraphicsShouldClose, "rune:gfx.setFPS": HostGraphicsSetFPS,
	"rune:gfx.deltaTime": HostGraphicsDeltaTime, "rune:gfx.beginFrame": HostGraphicsBegin,
	"rune:gfx.endFrame": HostGraphicsEnd, "rune:gfx.clear": HostGraphicsClear,
	"rune:gfx.rectangle": HostGraphicsRectangle, "rune:gfx.circle": HostGraphicsCircle,
	"rune:gfx.line": HostGraphicsLine, "rune:gfx.text": HostGraphicsText,
	"rune:gfx.keyDown": HostGraphicsKeyDown, "rune:gfx.mousePosition": HostGraphicsMousePosition,
	"rune:gfx.mousePressed": HostGraphicsMousePressed, "rune:gfx.mouseDown": HostGraphicsMouseDown,
}

func Reference(t *types.Type) bool {
	switch t.Kind {
	case types.String, types.Error, types.Func, types.Struct, types.Class, types.Set:
		return true
	case types.Opaque:
		return t.Name == "io.Reader" || t.Name == "json.Value" ||
			t.Name == "string.Builder" || t.Name == "string.Replacer" || t.Name == "async.Task"
	case types.Array:
		return SlotArray(t)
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
	ArrayAdaptiveUnsigned
	ArrayAdaptiveByte
)

func ArrayLayout(elem *types.Type) int {
	switch elem.Kind {
	case types.Signed:
		return ArrayAdaptive64
	case types.Unsigned:
		if types.IntBits(elem) == 8 {
			return ArrayAdaptiveByte
		}
		return ArrayAdaptiveUnsigned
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
	return Supported(t.Elem)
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
		t.Kind == types.Unsigned || t.Kind == types.Char
}

// NullBits reserves an out-of-range payload for narrow integers and booleans.
func NullBits(t *types.Type) (uint64, bool) {
	switch {
	case Reference(t):
		return 0, true
	case t.Kind == types.Bool, t.Kind == types.Char,
		(t.Kind == types.Signed || t.Kind == types.Unsigned) && types.IntBits(t) < 64:
		return 1 << 63, true
	case t.Kind == types.Float:
		return 0x7ff0000000000001, true
	default:
		return 0, false
	}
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

func TraceSupported(t *types.Type) bool {
	return Scalar(t) || t.Kind == types.String || t.Kind == types.Class || t.Kind == types.Error
}

func ErrorTypeKind(t *types.Type) int64 {
	switch t {
	case types.RangeErrorT:
		return 1
	case types.TypeErrorT:
		return 2
	case types.ArgumentErrorT:
		return 3
	default:
		return 0
	}
}

// TraceKind identifies the payload representation passed to rs_trace_value.
func TraceKind(t *types.Type) int {
	switch t.Kind {
	case types.Bool:
		return -2
	case types.Char:
		return -5
	case types.Class:
		return -7
	case types.Error:
		return -8
	case types.Unsigned:
		if types.IntBits(t) == 64 {
			return -6
		}
		return -4
	case types.String:
		return 0
	case types.Float:
		if t.Bits == 32 {
			return 32
		}
		return 64
	default:
		if _, ok := NullBits(t); ok {
			return -4
		}
		return -1
	}
}
