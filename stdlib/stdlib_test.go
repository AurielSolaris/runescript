package stdlib

import (
	"io"
	"strings"
	"testing"

	"github.com/AurielSolaris/runescript/internal/types"
)

// Every native function must return the Go type matching its declared
// result type when called with zero values; a mismatch would panic in the
// runtime's conversion.
func TestSignaturesMatchImplementations(t *testing.T) {
	for _, path := range Paths() {
		if path == "async" {
			continue // The VM calls these directly, as covered by TestAsyncInGoVM.
		}
		for _, f := range Lookup(path).All() {
			name := f.Name
			lanes := 0
			if path == "simd" {
				lanes = 2
				if strings.HasSuffix(name, "32") {
					lanes = 4
				}
			}
			args := make([]any, len(f.Params))
			for i, p := range f.Params {
				switch p.Kind {
				case types.String:
					args[i] = ""
				case types.Bool:
					args[i] = false
				case types.Signed, types.Unsigned:
					args[i] = int64(0)
				case types.Char:
					args[i] = rune('a')
				case types.Float:
					args[i] = 0.0
				case types.Opaque:
					switch p.Name {
					case JSONValue.Name:
						args[i] = jsonNull
					case fileReaderType.Name:
						args[i] = &fileReader{path: "closed"}
					case "http.Response":
						args[i] = &httpResponse{}
					case HTTPPending.Name:
						args[i] = &httpPending{result: &httpCompletion{response: &httpResponse{}}}
					case "http.StreamOptions":
						args[i] = &httpStreamOptions{}
					case "http.StreamResponse":
						args[i] = &httpStreamResponse{}
					case "socket.Listener", "socket.Connection":
						args[i] = &socketDescriptor{closed: true}
					case "socket.ReadResult":
						args[i] = &socketReadResult{}
					case "socket.Peer":
						args[i] = &socketPeer{}
					case "string.Builder":
						args[i] = new(strings.Builder)
					case "string.Replacer":
						args[i] = []replacement{}
					default:
						t.Fatalf("std:%s.%s: unsupported opaque parameter type %s", path, name, p)
					}
				case types.Array:
					switch {
					case p.Elem.Kind == types.String:
						args[i] = []string{}
					case p.Elem.Kind == types.Opaque:
						args[i] = []any{}
					case p.Elem.Kind == types.Float && p.Elem.Bits == 32:
						args[i] = make([]float32, lanes)
					case p.Elem.Kind == types.Float:
						args[i] = make([]float64, lanes)
					case p.Elem.Kind == types.Array && p.Elem.Elem.Kind == types.String:
						args[i] = [][]string{}
					case p.Elem.Kind == types.Array && p.Elem.Elem.Kind == types.Float && p.Elem.Elem.Bits == 32:
						args[i] = [][]float32{}
					case p.Elem.Kind == types.Array && p.Elem.Elem.Kind == types.Float:
						args[i] = [][]float64{}
					default:
						args[i] = make([]byte, lanes)
					}
				case types.Func:
					if p.Result.Kind == types.Char {
						args[i] = func(r rune) rune { return r }
					} else {
						args[i] = func(rune) bool { return false }
					}
				default:
					t.Fatalf("std:%s.%s: unsupported parameter type %s", path, name, p)
				}
			}
			out, faulted := call(t, f, args)
			if faulted {
				continue // e.g. fs.readFile(""): a deliberate failure
			}
			ok := false
			switch f.Result.Kind {
			case types.String:
				_, ok = out.(string)
			case types.Bool:
				_, ok = out.(bool)
			case types.Signed, types.Unsigned:
				_, ok = out.(int64)
			case types.Char:
				_, ok = out.(rune)
			case types.Float:
				_, ok = out.(float64)
			case types.Opaque:
				switch f.Result.Name {
				case JSONValue.Name:
					_, ok = out.(*jsonValue)
				case fileReaderType.Name:
					_, ok = out.(*fileReader)
				case "http.Response":
					_, ok = out.(*httpResponse)
				case HTTPPending.Name:
					_, ok = out.(*httpPending)
				case "http.StreamOptions":
					_, ok = out.(*httpStreamOptions)
				case "http.StreamResponse":
					_, ok = out.(*httpStreamResponse)
				case "socket.Listener", "socket.Connection":
					_, ok = out.(*socketDescriptor)
				case "socket.Interest":
					_, ok = out.(*socketInterest)
				case "socket.ReadResult":
					_, ok = out.(*socketReadResult)
				case "socket.Peer":
					_, ok = out.(*socketPeer)
				case "string.Builder":
					_, ok = out.(*strings.Builder)
				case "string.Replacer":
					_, ok = out.([]replacement)
				}
			case types.Struct:
				fields, isStruct := out.([]any)
				ok = isStruct && len(fields) == len(f.Result.Fields)
			case types.Array:
				switch e := f.Result.Elem; {
				case e.Kind == types.String:
					_, ok = out.([]string)
				case e.Kind == types.Opaque:
					_, ok = out.([]any)
				case e.Kind == types.Float && e.Bits == 32:
					_, ok = out.([]float32)
				case e.Kind == types.Float:
					_, ok = out.([]float64)
				case e.Kind == types.Array && e.Elem.Kind == types.String:
					_, ok = out.([][]string)
				case e.Kind == types.Array && e.Elem.Kind == types.Float && e.Elem.Bits == 32:
					_, ok = out.([][]float32)
				case e.Kind == types.Array && e.Elem.Kind == types.Float:
					_, ok = out.([][]float64)
				default:
					_, ok = out.([]byte)
				}
			case types.Void:
				ok = out == nil
			}
			if !ok {
				t.Errorf("std:%s.%s: declared %s but returned %T", path, name, f.Result, out)
			}
		}
	}
}

// call runs f with args in a test environment (an empty standard input,
// and output discarded). faulted reports a Fault, a deliberate failure.
func call(t *testing.T, f *Func, args []any) (out any, faulted bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(Fault); !ok {
				panic(r)
			}
			faulted = true
		}
	}()
	if f.EnvImpl != nil {
		env := NewEnv(io.Discard, io.Discard, nil, nil)
		defer env.CloseFileReaders()
		defer env.CloseSockets()
		dir := t.TempDir()
		env.Getwd = func() (string, error) { return dir, nil }
		return f.EnvImpl(env, args), false
	}
	return f.Impl(args), false
}

func TestStringPackageIsComplete(t *testing.T) {
	// The functions of Go's strings package expressible so far, plus len,
	// runeCount, and slice, which stand in for Go's len(s),
	// utf8.RuneCountInString, and s[i:j] (OQ-STR-03), and bytes/fromBytes
	// for []byte(s) and string(b) (OQ-FS-01).
	want := []string{
		"len", "runeCount", "slice", "bytes", "fromBytes",
		"containsFunc", "containsRune", "indexFunc", "indexRune", "lastIndexFunc", "map",
		"trimFunc", "trimLeftFunc", "trimRightFunc",
		"fields", "fieldsFunc", "join", "split", "splitAfter", "splitAfterN", "splitN",
		"clone", "compare", "contains", "containsAny", "count", "equalFold",
		"hasPrefix", "hasSuffix", "index", "indexAny", "lastIndex", "lastIndexAny",
		"repeat", "replace", "replaceAll", "toLower", "toTitle", "toUpper",
		"toValidUTF8", "trim", "trimLeft", "trimPrefix", "trimRight", "trimSpace", "trimSuffix",
		"cut", "builder", "writeString", "builderString", "builderLen", "resetBuilder", "replacer", "replaceWith",
	}
	p := Lookup("string")
	if p == nil || p.Qualifier != "string" {
		t.Fatal("std:string is not registered")
	}
	if len(p.Funcs) != len(want) {
		t.Errorf("std:string has %d functions, want %d", len(p.Funcs), len(want))
	}
	for _, name := range want {
		if p.Funcs[name] == nil {
			t.Errorf("std:string.%s is missing", name)
		}
	}
}
