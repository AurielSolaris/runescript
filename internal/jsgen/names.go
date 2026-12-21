package jsgen

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/types"
)

// name chooses the JavaScript names of top-level functions. When the
// program has several packages they are named pkg$name (org$x$geom$area).
// Private functions of different files may share a name; the second one
// becomes name$2, and so on. RuneScript names never contain '$', so these
// names cannot collide with each other or with nested functions and
// variables.
func (g *gen) name(funcs []*ir.Func, qualify bool) {
	g.fnames = map[*ir.Func]string{}
	used := map[string]int{}
	for _, f := range funcs {
		name := jsName(f.Name)
		if qualify {
			name = strings.ReplaceAll(f.Pkg, ".", "$") + "$" + f.Name
		}
		used[name]++
		if n := used[name]; n > 1 {
			name += "$" + strconv.Itoa(n)
		}
		g.fnames[f] = name
	}
}

// funcName is f's JavaScript name.
func (g *gen) funcName(f *ir.Func) string {
	if name, ok := g.fnames[f]; ok {
		return name
	}
	return jsName(f.Name)
}

// ---- names and literals ----

// reserved lists JavaScript reserved words and the names strict mode does
// not allow as bindings. RuneScript identifiers cannot contain '$', so
// appending one never collides with another RuneScript name or with the
// generator's own '$'-prefixed names.
var reserved = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`await break case catch class const continue
		debugger default delete do else enum export extends false finally for
		function if implements import in instanceof interface let new null
		package private protected public return static super switch this throw
		true try typeof var void while with yield arguments eval undefined NaN
		Infinity`) {
		reserved[w] = true
	}
}

// kindCode names a conversion operand or destination for the runtime's
// cast: i(nt), u(int), f(loat or float64), f32, s(tring), or b(ool).
func kindCode(t *types.Type) string {
	switch t.Kind {
	case types.Signed:
		if t.Bits != 0 {
			return "i" + strconv.Itoa(t.Bits)
		}
		return "i"
	case types.Unsigned:
		if t.Bits != 0 {
			return "u" + strconv.Itoa(t.Bits)
		}
		return "u"
	case types.Float:
		if t.Bits == 32 {
			return "f32"
		}
		return "f"
	case types.String:
		return "s"
	case types.Bool:
		return "b"
	case types.Char:
		return "c"
	}
	panic("jsgen: conversion of " + t.Name)
}

// fieldKey is the property name of a struct field in JavaScript. A field
// named __proto__ would set the object's prototype, so it is renamed.
func fieldKey(name string) string {
	if name == "__proto__" {
		return "$__proto__"
	}
	return name
}

// formatter returns the name of a function that shows a struct of type t
// as trace does, Point{x: 1, name: "a"}, defining it on first use.
func (g *gen) formatter(t *types.Type) string {
	if name, ok := g.formatters[t]; ok {
		return g.routeRef(name)
	}
	name := "$show" + strconv.Itoa(len(g.formatters)) + "_" + t.Name
	g.formatters[t] = name
	var parts []string
	for i, f := range t.Fields {
		v := "v." + fieldKey(f.Name)
		switch ft := f.Type; {
		case ft.Kind == types.String:
			v = `'"' + ` + v + ` + '"'`
		case ft.Kind == types.Char:
			v = `"'" + String.fromCodePoint(` + v + `) + "'"`
		case ft.Kind == types.Float && ft.Bits == 32:
			v = g.use("f32str") + "(" + v + ")"
		case ft.Kind == types.Struct:
			v = g.formatter(ft) + "(" + v + ")"
		case ft.Kind == types.Class:
			v = quote("[object " + ft.Name + "]")
		default:
			v = "String(" + v + ")"
		}
		sep := ", "
		if i == 0 {
			sep = ""
		}
		parts = append(parts, quote(sep+f.Name+": ")+" + (v."+fieldKey(f.Name)+" === null ? \"null\" : "+v+")")
	}
	body := quote(t.Name + "{")
	for _, p := range parts {
		body += " + " + p
	}
	body += ` + "}"`
	fmt.Fprintf(&g.fmts, "  const %s = (v) => v === null ? \"null\" : %s;\n", name, body)
	return g.routeRef(name)
}

// class returns the name of the JavaScript class whose instances are the
// objects of class t, defining it on first use. Its constructor takes the
// fields' values in declaration order.
func (g *gen) class(t *types.Type) string {
	if name, ok := g.classes[t]; ok {
		return g.routeRef(name)
	}
	name := "$class" + strconv.Itoa(len(g.classes)) + "_" + t.Name
	g.classes[t] = name
	params := make([]string, len(t.Fields))
	sets := make([]string, len(t.Fields))
	for i, f := range t.Fields {
		params[i] = "f" + strconv.Itoa(i)
		sets[i] = " this." + fieldKey(f.Name) + " = " + params[i] + ";"
	}
	fmt.Fprintf(&g.fmts, "  class %s extends %s { constructor(%s) { super();%s } }\n", name, g.use("Obj"), strings.Join(params, ", "), strings.Join(sets, "")+g.externObjectRegistration(t))
	return g.routeRef(name)
}

// charComment renders a char constant for a comment: the character
// itself if it is printable and cannot end the comment, else U+XXXX.
func charComment(r rune) string {
	if unicode.IsPrint(r) && r != '*' && r != '/' {
		return "'" + string(r) + "'"
	}
	return fmt.Sprintf("U+%04X", r)
}

func jsName(name string) string {
	if reserved[name] {
		return name + "$"
	}
	return name
}

// quote renders s as a JavaScript string literal. s is valid UTF-8, and
// non-ASCII characters are written as themselves.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7F || r == 0x2028 || r == 0x2029 || r == utf8.RuneError:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
