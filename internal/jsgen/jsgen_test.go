package jsgen

import (
	"regexp"
	"strings"
	"testing"

	"github.com/AurielSolaris/runescript/internal/checker"
	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/loader"
)

func generate(t *testing.T, src string) (string, []*diagnostics.Diagnostic) {
	t.Helper()
	prog, diags := loader.LoadSource(diagnostics.NewSource("t.rsc", []byte(src)), t.TempDir())
	if diags != nil {
		t.Fatal(diags)
	}
	info, diags := checker.Check(prog)
	if diags != nil {
		t.Fatal(diags)
	}
	out, diags, err := Generate(ir.Lower(info), Options{Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return string(out), diags
}

func program(js string) string {
	_, after, _ := strings.Cut(js, "// ---- program ----")
	body, _, _ := strings.Cut(after, "export { RuneScriptError }")
	return body
}

// No integer operation reaches JavaScript's own arithmetic operators: each
// goes through a range-checked runtime helper with its source position.
func TestArithmeticIsChecked(t *testing.T) {
	js, _ := generate(t, `package p;
public uint f(uint a, uint b) { return a * b - a / b + a % b; }
public uint g(uint a, uint b) { uint p = a * b; uint q = a / b; uint r = a % b; return p + q + r; }
protected int main() {
    trace(f(20, 2), g(20, 2));
    int x = 3;
    x += 4;
    x++;
    int y = -x;
    return -x * 2 + y;
}
`)
	body := program(js)
	if m := regexp.MustCompile(`[a-z0-9)] [-+*/%] `).FindString(body); m != "" {
		t.Errorf("raw arithmetic operator %q in generated code:\n%s", m, body)
	}
	// Single operations use the int32/uint32 helpers; nested ones compute
	// wide intermediates with $ga (OQ-NUM-01), checking only the outermost
	// result against the type.
	for _, want := range []string{"$mulU($requireValue(a,", "$divU($requireValue(a,", "$modU($requireValue(a,", "x = $addI($requireValue(x,", "$subI(0, $requireValue(x,",
		`$ga("*", $requireValue(a,`, `$ga("-", 0, $requireValue(x,`, `"w",`, `, "i", `, `, "u", `} {
		if !strings.Contains(body, want) {
			t.Errorf("generated code lacks %q:\n%s", want, body)
		}
	}
}

func TestReservedNamesAreRenamed(t *testing.T) {
	js, _ := generate(t, `package p;
public int delete(int super) { return super; }
protected int main() { int var = delete(1); return var; }
`)
	for _, want := range []string{"function delete$(super$, $site)", "let var$ = delete$(1,", "return var$;"} {
		if !strings.Contains(js, want) {
			t.Errorf("generated code lacks %q", want)
		}
	}
}

func TestQuote(t *testing.T) {
	cases := map[string]string{
		"plain":         `"plain"`,
		"q\"b\n\n\t\r":  `"q\"b\n\n\t\r"`,
		"\x00\x1f\x7f":  `"\u0000\u001f\u007f"`,
		"é😀":            `"é😀"`,
		"line\u2028sep": `"line\u2028sep"`,
	}
	for in, want := range cases {
		if got := quote(in); got != want {
			t.Errorf("quote(%q) = %s, want %s", in, got, want)
		}
	}
}

// Unicode tables are only included when the program uses them.
func TestTablesOnlyWhenUsed(t *testing.T) {
	plain, _ := generate(t, "package p;\nprotected int main() { trace(1); return 0; }\n")
	upper, _ := generate(t, "package p;\nuse \"std:string\";\nprotected int main() { trace(string.toUpper(\"a\")); return 0; }\n")
	// A program without std:string has no std:string section at all.
	if strings.Contains(plain, "upper = lazy(") || strings.Contains(upper, "upper = lazy([])") {
		t.Error("toUpper table inclusion is wrong")
	}
	if strings.Contains(upper, "lower = lazy(") {
		t.Error("unused toLower table was included")
	}
}

func TestReachableFunctionsAndRuntimeMembers(t *testing.T) {
	js, _ := generate(t, `package p;
use "std:string";
use "std:math";

public int deadCycle(int x) { return deadPeer(x); }
public int deadPeer(int x) { return deadCycle(x); }
public float64 deadTrig(float64 x) { return math.sin(x); }
public bool isB(char c) { return c == 'b'; }
public int search(bool(char) match) { return string.indexFunc("abc", match); }

protected int main() {
    public int unused() { return 99; }
    public int used() { return search(isB); }
    trace(math.sqrt(4.0));
    return used();
}
`)
	for _, want := range []string{
		"function main(", "function used(", "function search(", "function isB(",
		"sqrt: Math.sqrt,", "indexFunc(s, f, last)", "indexFunc: (s, f)",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("generated code lacks %q", want)
		}
	}
	for _, absent := range []string{
		"function deadCycle(", "function deadPeer(", "function deadTrig(", "function unused(",
		"function sin(", "function trigReduce(", "const addI =", "trimPrefix:",
	} {
		if strings.Contains(js, absent) {
			t.Errorf("generated code includes %q", absent)
		}
	}
}
