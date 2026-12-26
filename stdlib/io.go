package stdlib

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/AurielSolaris/runescript/internal/types"
)

// std:io: standard output without a newline, colored error and warning
// lines on standard error, and standard input. trace stays the everyday
// way to print a line.
//
// Input is read as bytes: readByte returns them one at a time, and
// readLine and readAll decode UTF-8, replacing invalid bytes with U+FFFD
// the way the JavaScript runtime's TextDecoder does (decodeUTF8).
// Stream reads and writes preserve bytes and also support file readers.

// ANSI colors of io.error and io.warn lines.
const (
	red    = "\x1b[31m"
	yellow = "\x1b[33m"
	reset  = "\x1b[0m"
)

func init() {
	S, I, B, V := types.StringT, types.Int, types.BoolT, types.VoidT
	p := &Package{Path: "io", Qualifier: "io", Types: map[string]*types.Type{"Reader": fileReaderType}}
	BA := types.NewArray(types.Uint8)
	p.add(
		envFn("print", V, func(env *Env, a []any) any {
			io.WriteString(env.Stdout, str(a[0]))
			return nil
		}, S),
		envFn("error", V, func(env *Env, a []any) any {
			colorLine(env, red, str(a[0]))
			return nil
		}, S),
		envFn("warn", V, func(env *Env, a []any) any {
			colorLine(env, yellow, str(a[0]))
			return nil
		}, S),
		streamFunc("commonPrefix", "streamCommonPrefix", I, func(_ *Env, a []any) any {
			left := byteSpan(a[0].([]byte), a[1].(int64), a[4].(int64))
			right := byteSpan(a[2].([]byte), a[3].(int64), a[4].(int64))
			return int64(commonBytePrefix(left, right))
		}, BA, I, BA, I, I),
		streamFunc("countByte", "streamCountByte", I, func(_ *Env, a []any) any {
			data := byteSpan(a[0].([]byte), a[1].(int64), a[2].(int64))
			return int64(bytes.Count(data, []byte{byte(a[3].(int64))}))
		}, BA, I, I, types.Uint8),
		streamFunc("write", "streamWrite", V, func(env *Env, a []any) any {
			data := a[0].([]byte)
			if n, err := env.Stdout.Write(data); err != nil || n != len(data) {
				panic(Fault{Type: "Error", Message: "cannot write standard output"})
			}
			return nil
		}, BA),
		streamFunc("read", "streamReadInput", BA, func(env *Env, a []any) any {
			data, err := readChunk(env.Stdin, int(a[0].(int64)))
			if err != nil {
				panic(Fault{Type: "Error", Message: "cannot read standard input"})
			}
			return data
		}, I),
		streamFunc("open", "streamOpen", fileReaderType, func(env *Env, a []any) any {
			return openReader(env, str(a[0]))
		}, S),
		streamFunc("read", "streamReadFile", BA, func(_ *Env, a []any) any {
			reader := a[0].(*fileReader)
			if reader.file == nil {
				fsFail("read", reader.path, "reader is closed")
			}
			data, err := readChunk(reader.buffer, int(a[1].(int64)))
			if err != nil {
				fsErr("read", reader.path, err)
			}
			return data
		}, fileReaderType, I),
		streamFunc("close", "streamClose", V, func(env *Env, a []any) any {
			reader := a[0].(*fileReader)
			if err := reader.close(env); err != nil {
				fsErr("close", reader.path, err)
			}
			return nil
		}, fileReaderType),
		envFn("readLine", S, func(env *Env, a []any) any { return readLine(env) }),
		envFn("readAll", S, func(env *Env, a []any) any {
			data, err := io.ReadAll(env.Stdin)
			if err != nil {
				panic(Fault{Type: "Error", Message: "cannot read standard input: " + err.Error()})
			}
			return decodeUTF8(data)
		}),
		envFn("readByte", I, func(env *Env, a []any) any {
			c, err := env.Stdin.ReadByte()
			if err != nil {
				return int64(-1)
			}
			return int64(c)
		}),
		envFn("atEnd", B, func(env *Env, a []any) any {
			_, err := env.Stdin.Peek(1)
			return err != nil
		}),
	)
	register(p)
}

func byteSpan(data []byte, start, count int64) []byte {
	if start < 0 || count < 0 || start > int64(len(data)) || count > int64(len(data))-start {
		panic(Fault{Type: "RangeError", Message: "byte range out of bounds"})
	}
	return data[start : start+count]
}

// Use the standard library allocator-free byte comparisons, which dispatch
// to the CPU's supported implementations.
func commonBytePrefix(left, right []byte) int {
	if bytes.Equal(left, right) {
		return len(left)
	}
	matched := 0
	for len(left) > 1 {
		middle := len(left) / 2
		if bytes.Equal(left[:middle], right[:middle]) {
			matched += middle
			left, right = left[middle:], right[middle:]
		} else {
			left, right = left[:middle], right[:middle]
		}
	}
	return matched
}

func streamFunc(name, jsName string, result *types.Type, impl func(*Env, []any) any, params ...*types.Type) *Func {
	f := envFn("stream."+name, result, impl, params...)
	f.JSName = jsName
	return f
}

// colorLine writes text and a newline to standard error, colored when the
// environment allows it.
func colorLine(env *Env, color, text string) {
	if env.Color {
		fmt.Fprint(env.Stderr, color+text+reset+"\n")
		return
	}
	fmt.Fprint(env.Stderr, text+"\n")
}

// readLine reads the next line of standard input without its "\n" or
// "\r\n". At the end of the input it returns what is left, which is ""
// once everything has been read (atEnd tells the two apart).
func readLine(env *Env) string {
	line, err := env.Stdin.ReadBytes('\n')
	if err != nil && err != io.EOF {
		panic(Fault{Type: "Error", Message: "cannot read standard input: " + err.Error()})
	}
	s := decodeUTF8(line)
	s = strings.TrimSuffix(s, "\n")
	return strings.TrimSuffix(s, "\r")
}

// readChunk returns at most limit bytes, blocking only until bytes are
// available. Peek leaves an error pending until buffered bytes are consumed.
func readChunk(r *bufio.Reader, limit int) ([]byte, error) {
	if limit <= 0 {
		panic(Fault{Type: "ArgumentError", Message: "byte count must be positive"})
	}
	if _, err := r.Peek(1); err != nil {
		if err == io.EOF {
			return nil, nil
		}
		return nil, err
	}
	data := make([]byte, min(limit, r.Buffered()))
	n, err := r.Read(data)
	return data[:n], err
}
