package asmgen

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/AurielSolaris/runescript/internal/inlinec"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// NativeOutput holds the NASM and C translation units for one executable.
type NativeOutput struct {
	Assembly []byte
	cSources []string
}

func EmitNative(p *ir.Program, arch string, simd bool) (NativeOutput, error) {
	name, dialect := InlineArchitecture(arch)
	if d := ir.InlineCDiagnostic(p, name, dialect); d != nil {
		return NativeOutput{}, d
	}
	symbols := make(map[*ir.Func]string)
	var out NativeOutput
	for i, f := range p.Funcs {
		for _, body := range f.CBodies {
			if body.Arch == dialect {
				symbol := fmt.Sprintf("rs_inline_c_%d", i)
				symbols[f] = symbol
			}
		}
	}
	assembly, err := emitAssembly(p, arch, simd, symbols)
	if err != nil {
		return NativeOutput{}, err
	}
	out.Assembly = assembly
	for _, f := range p.Funcs {
		if symbol := symbols[f]; symbol != "" {
			for _, body := range f.CBodies {
				if body.Arch == dialect {
					out.cSources = append(out.cSources, cTranslationUnit(f, body, symbol))
				}
			}
		}
	}
	return out, nil
}

// The header preamble must precede the generated function signature. Leave
// later directives in the body and let the C compiler handle them.
var cPreamble = regexp.MustCompile(`^(?:[ \t\r\n]+|//[^\n]*\n|(?s:/\*.*?\*/)|#[ \t]*include[ \t]*[<"][^\n]*\n)*`)

func cTranslationUnit(f *ir.Func, body inlinec.Body, symbol string) string {
	var c strings.Builder
	c.WriteString(`#define _GNU_SOURCE
#ifdef __i386__
#define _FILE_OFFSET_BITS 64
#define _TIME_BITS 64
#endif
#include <stdint.h>
#include <stdbool.h>
#include <string.h>
`)
	file := "<inline C>"
	if body.Site.Start.File != nil {
		file = body.Site.Start.File.Name
	}
	line := body.Site.Start.Line
	preamble := cPreamble.FindString(body.Text)
	if strings.Contains(preamble, "#") {
		fmt.Fprintf(&c, "#line %d %s\n%s\n", line, strconv.Quote(file), preamble)
		line += strings.Count(preamble, "\n")
	} else {
		preamble = ""
	}
	fmt.Fprintf(&c, "static %s rs_inline_body(", inlinec.CType(f.Type.Result))
	var params, args []string
	floatParam := false
	for i, param := range f.Params {
		ctype := inlinec.CType(param.Type)
		params = append(params, ctype+" "+param.Name)
		slot := fmt.Sprintf("args[%d]", len(f.Params)-1-i)
		if param.Type.Kind == types.Float {
			floatParam = true
			slot = "rs_inline_as_double(" + slot + ")"
		}
		args = append(args, "("+ctype+")"+slot)
	}
	if len(params) == 0 {
		params = append(params, "void")
	}
	fmt.Fprintf(&c, "%s) {\n#line %d %s\n%s\n}\n", strings.Join(params, ", "), line,
		strconv.Quote(file), strings.TrimPrefix(body.Text, preamble))
	fmt.Fprintf(&c, "#line 1 %s\n", strconv.Quote(symbol+".c"))
	if floatParam {
		c.WriteString("static double rs_inline_as_double(uint64_t bits) { double value; memcpy(&value, &bits, sizeof(value)); return value; }\n")
	}
	fmt.Fprintf(&c, "__attribute__((visibility(\"hidden\"))) uint64_t %s(const uint64_t *args) {\n", symbol)
	call := "rs_inline_body(" + strings.Join(args, ", ") + ")"
	switch f.Type.Result.Kind {
	case types.Void:
		fmt.Fprintf(&c, "    %s;\n    return 0;\n", call)
	case types.Float:
		fmt.Fprintf(&c, "    %s value = %s;\n", inlinec.CType(f.Type.Result), call)
		c.WriteString(`    double widened = (double)value;
    uint64_t bits;
    memcpy(&bits, &widened, sizeof(bits));
    if ((bits & UINT64_C(0x7fffffffffffffff)) > UINT64_C(0x7ff0000000000000))
        return UINT64_C(0x7ff8000000000000);
    return bits;
`)
	default:
		fmt.Fprintf(&c, "    return (uint64_t)%s;\n", call)
	}
	c.WriteString("}\n")
	return c.String()
}
