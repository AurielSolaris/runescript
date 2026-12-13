package runtime_test

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/runtime"
	"github.com/AurielSolaris/runescript/stdlib"
)

func run(t *testing.T, src string) (string, int, error) {
	t.Helper()
	var out strings.Builder
	code, diags, err := driver.Run([]byte(src), &out)
	if diags != nil {
		t.Fatalf("compile errors: %v", diags)
	}
	return out.String(), code, err
}

func TestNestedCallArguments(t *testing.T) {
	src := []byte(`package p;
use "std:string";

public int record(int n) { trace(n); return n; }
public int pair(int a, int b) { return a * 10 + b; }
public int fail() { throw new Error("argument failed"); }

protected int main() {
    int(int, int) f = pair;
    int value = f(record(1), f(record(2), record(3)));
    trace(value);
    try {
        value = f(record(4), f(fail(), record(5)));
    } catch (Error e) {
        trace(e.message);
    } finally {
        trace(pair(6, 7));
    }
    int found = pair(record(8), string.indexFunc("ab", (char c) => pair((int) c, 0) == 980));
    trace(found);
    return 0;
}
`)
	info, diags := driver.Check(src)
	if len(diags) != 0 {
		t.Fatalf("check: %v", diags)
	}
	p := ir.Lower(info)
	if err := ir.Verify(p); err != nil {
		t.Fatal(err)
	}
	const want = "1\n2\n3\n33\n4\nargument failed\n67\n8\n81\n"
	for _, engine := range []struct {
		name string
		run  func(*ir.Program, *stdlib.Env) (int, error)
	}{
		{"tree", runtime.RunEnv},
		{"compiled", runtime.RunCompiledEnv},
	} {
		t.Run(engine.name, func(t *testing.T) {
			var out strings.Builder
			code, err := engine.run(p, stdlib.NewEnv(&out, io.Discard, nil, nil))
			if err != nil || code != 0 || out.String() != want {
				t.Fatalf("output %q, exit %d, error %v", out.String(), code, err)
			}
		})
	}
}

func TestPrograms(t *testing.T) {
	cases := []struct {
		name, src, out string
		code           int
	}{
		{"exit code", "package p;\nprotected int main() { return 7; }", "", 7},
		{"void main", "package p;\nprotected int main() { trace(\"hi\"); return 0; }", "hi\n", 0},
		{"trace joins with spaces", "package p;\nprotected int main() { trace(\"a\", 1, -2, true, false); return 0; }", "a 1 -2 true false\n", 0},
		{"trace no args", "package p;\nprotected int main() { trace(); return 0; }", "\n", 0},
		{"string escapes", "package p;\nprotected int main() { trace(\"q\\\"\\\\\"); return 0; }", "q\"\\\n", 0},
		{"arithmetic", "package p;\nprotected int main() { int x = 7; trace(x + 2, x - 9, x * 3, x / 2, x % 4, -x); return 0; }", "9 -2 21 3 3 -7\n", 0},
		{"truncating division", "package p;\nprotected int main() { int x = -7; trace(x / 2, x % 2); return 0; }", "-3 -1\n", 0},
		{"precedence", "package p;\nprotected int main() { trace(2 + 3 * 4, (2 + 3) * 4); return 0; }", "14 20\n", 0},
		{"constant folding", "package p;\nprotected int main() { trace(10 - 3, 7 / 2, -7 % 2, -7 / 2, -(4 - 9)); return 0; }", "7 3 -1 -3 5\n", 0},
		{"large intermediate constants fold exactly", "package p;\nprotected int main() { trace(4000000000 / 2 - 1999999999); return 0; }", "1\n", 0},
		{"comparisons", "package p;\nprotected int main() { int a = 1; int b = 2; trace(a < b, a <= a, a > b, b >= a, a == b, a != b); return 0; }", "true true false true false true\n", 0},
		{"string equality", "package p;\nprotected int main() { string s = \"x\"; trace(s == \"x\", s != \"x\"); return 0; }", "true false\n", 0},
		{"assignment", "package p;\nprotected int main() { int x = 1; x = 5; x += 2; x -= 1; x *= 3; x /= 2; x %= 5; trace(x); return 0; }", "4\n", 0},
		{"inc dec", "package p;\nprotected int main() { int x = 0; x++; x++; x--; trace(x); return 0; }", "1\n", 0},
		{"if else chain", "package p;\npublic void f(int n) { if (n < 0) { trace(\"neg\"); } else if (n == 0) { trace(\"zero\"); } else { trace(\"pos\"); } }\nprotected int main() { f(-1); f(0); f(1); return 0; }", "neg\nzero\npos\n", 0},
		{"while", "package p;\nprotected int main() { int i = 0; while (i < 3) { trace(i); i++; } return 0; }", "0\n1\n2\n", 0},
		{"for", "package p;\nprotected int main() { for (int i = 3; i > 0; i--) { trace(i); } return 0; }", "3\n2\n1\n", 0},
		{"break continue", "package p;\nprotected int main() { for (int i = 0; i < 10; i++) { if (i == 1) { continue; } if (i == 3) { break; } trace(i); } return 0; }", "0\n2\n", 0},
		{"for without clauses", "package p;\nprotected int main() { int i = 0; for (;;) { i++; if (i == 4) { break; } } trace(i); return 0; }", "4\n", 0},
		{"while continue", "package p;\nprotected int main() { int i = 0; while (i < 4) { i++; if (i % 2 == 0) { continue; } trace(i); } return 0; }", "1\n3\n", 0},
		{"nested loops break inner", "package p;\nprotected int main() { for (int i = 0; i < 2; i++) { for (int j = 0; j < 5; j++) { if (j == 2) { break; } trace(i, j); } } return 0; }", "0 0\n0 1\n1 0\n1 1\n", 0},
		{"return from loop", "package p;\npublic int find() { for (int i = 0; i < 100; i++) { if (i * i > 50) { return i; } } return -1; }\nprotected int main() { trace(find()); return 0; }", "8\n", 0},
		{"short circuit", "package p;\npublic bool boom() { trace(\"boom\"); return true; }\nprotected int main() { trace(false && boom(), true || boom()); return 0; }", "false true\n", 0},
		{"recursion", "package p;\npublic int fact(int n) { if (n <= 1) { return 1; } return n * fact(n - 1); }\nprotected int main() { trace(fact(10)); return 0; }", "3628800\n", 0},
		{"arguments are copied", "package p;\npublic int inc(int n) { int m = n; m++; return m; }\nprotected int main() { int x = 1; trace(inc(x), x); return 0; }", "2 1\n", 0},
		{"scopes reset per iteration", "package p;\nprotected int main() { for (int i = 0; i < 2; i++) { int y = i * 10; trace(y); } return 0; }", "0\n10\n", 0},
		{"uint max", "package p;\nprotected int main() { uint u = 4294967295; trace(u); return 0; }", "4294967295\n", 0},
		{"int bounds", "package p;\nprotected int main() { int lo = -2147483648; int hi = 2147483647; trace(lo, hi); return 0; }", "-2147483648 2147483647\n", 0},
		{"sint same as int", "package p;\nprotected int main() { sint s = -3; int i = s; return i + 3; }", "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, code, err := run(t, c.src)
			if err != nil {
				t.Fatalf("runtime error: %v", err)
			}
			if out != c.out || code != c.code {
				t.Errorf("got output %q exit %d, want %q exit %d", out, code, c.out, c.code)
			}
		})
	}
}

func TestCompiledArrayAssignments(t *testing.T) {
	out, code, err := run(t, `package p;

public Array<int> target(Array<int> a) { trace("array"); return a; }
public int offset(int i) { trace("index"); return i; }
public int rhs(Array<int> a, bool shrink) {
    trace("value");
    if (shrink) { a.pop(); }
    return 3;
}
public void plain(Array<int> a) {
    target(a)[offset(1)] = rhs(a, false);
}
public void compound(Array<int> a, bool shrink) {
    target(a)[offset(1)] += rhs(a, shrink);
}
protected int main() {
    Array<int> a = [1, 2];
    Array<int> alias = a;
    compound(a, false);
    trace(alias.length, alias[1]);
    try { compound(a, true); }
    catch (RangeError e) { trace(e.message); }
    try { compound(a, false); }
    catch (RangeError e) { trace(e.message); }
    try { plain(a); }
    catch (RangeError e) { trace(e.message); }
    trace(alias.length, alias[0]);
    return 0;
}
`)
	const want = `array
index
value
2 5
array
index
value
index 1 is out of range for an array of length 1
array
index
index 1 is out of range for an array of length 1
array
index
value
index 1 is out of range for an array of length 1
1 1
`
	if out != want || code != 0 || err != nil {
		t.Fatalf("output %q, exit %d, error %v", out, code, err)
	}
}

func TestNumericArrayStorage(t *testing.T) {
	out, code, err := run(t, `package p;
use "std:string";

protected int main() {
    Array<uint64> a = [18446744073709551615, uint64.null, 0];
    Array<uint64> alias = a;
    Array<uint64> copy = a.slice(0, 3);
    a.insert(1, 42);
    trace(alias.length, copy.length, a.removeAt(1), a.indexOf(uint64.null));
    try { a.sort(); }
    catch (TypeError e) { trace(alias[0], alias[1], alias[2]); }
    a[1] = 7;
    a.sort();
    a.reverse();
    trace(alias[0], alias[1], alias.pop(), copy[1]);
    float64 zero = 0.0;
    Array<float64> fs = [-zero, zero / zero];
    trace(1.0 / fs[0], fs.contains(fs[1]), fs.contains(zero));
    float32 f = (float32) 16777216;
    Array<float32> rounded = [f + (float32) 1];
    trace(rounded[0]);
    Array<uint8> bytes = [(uint8) 65, uint8.null];
    try { trace(string.fromBytes(bytes)); }
    catch (TypeError e) { trace(e.errorID); }
    bytes.pop();
    trace(string.fromBytes(bytes));
    return 0;
}
`)
	const want = `4 3 42 1
18446744073709551615 null 0
18446744073709551615 7 0 null
-Infinity false true
16777216
13
A
`
	if out != want || code != 0 || err != nil {
		t.Fatalf("output %q, exit %d, error %v", out, code, err)
	}
}

func TestRuntimeErrors(t *testing.T) {
	cases := []struct {
		name, src string
		code      diagnostics.Code
		pos       string
	}{
		{"int overflow", "package p;\nprotected int main() {\n    int x = 2147483647;\n    x = x + 1;\n    return 0;\n}", diagnostics.RunOverflow, "4:11"},
		{"int overflow increment", "package p;\nprotected int main() {\n    int x = 2147483647;\n    x++;\n    return 0;\n}", diagnostics.RunOverflow, "4:5"},
		{"int underflow", "package p;\nprotected int main() {\n    int x = -2147483648;\n    x -= 1;\n    return 0;\n}", diagnostics.RunOverflow, "4:5"},
		{"negate min int", "package p;\nprotected int main() {\n    int x = -2147483648;\n    trace(-x);\n    return 0;\n}", diagnostics.RunOverflow, "4:11"},
		{"mul overflow", "package p;\nprotected int main() {\n    int x = 65536;\n    trace(x * x);\n    return 0;\n}", diagnostics.RunOverflow, "4:13"},
		{"uint below zero", "package p;\nprotected int main() {\n    uint u = 0;\n    u--;\n    return 0;\n}", diagnostics.RunOverflow, "4:5"},
		{"uint overflow", "package p;\nprotected int main() {\n    uint u = 4294967295;\n    trace(u + 1);\n    return 0;\n}", diagnostics.RunOverflow, "4:13"},
		{"divide by zero", "package p;\nprotected int main() {\n    int z = 0;\n    trace(1 / z);\n    return 0;\n}", diagnostics.RunDivideByZero, "4:13"},
		{"modulo by zero", "package p;\nprotected int main() {\n    int z = 0;\n    trace(1 % z);\n    return 0;\n}", diagnostics.RunDivideByZero, "4:13"},
		{"null local operand", "package p;\nprotected int main() {\n    int n;\n    return n + 1;\n}", diagnostics.RunNullValue, "4:14"},
		{"array read out of bounds", "package p;\nprotected int main() {\n    Array<int> a = [1];\n    return a[1];\n}", diagnostics.RunIndex, "4:12"},
		{"array write out of bounds", "package p;\nprotected int main() {\n    Array<int> a = [1];\n    a[1] = 2;\n    return 0;\n}", diagnostics.RunIndex, "4:5"},
		{"infinite recursion", "package p;\npublic void f() {\n    f();\n}\nprotected int main() { f(); return 0; }", diagnostics.RunCallDepth, "3:5"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := run(t, c.src)
			var re *runtime.Error
			if !errors.As(err, &re) {
				t.Fatalf("expected runtime error %s, got %v", c.code, err)
			}
			if re.Diag.Code != c.code || re.Diag.Span.Start.String() != c.pos {
				t.Errorf("got %s at %s (%s), want %s at %s", re.Diag.Code, re.Diag.Span.Start, re.Diag.Message, c.code, c.pos)
			}
		})
	}
}

func TestOutputBeforeRuntimeErrorIsKept(t *testing.T) {
	out, _, err := run(t, "package p;\nprotected int main() { trace(\"before\"); int z = 0; trace(1 / z); return 0; }")
	if err == nil || out != "before\n" {
		t.Errorf("got %q, %v", out, err)
	}
}

func TestStdString(t *testing.T) {
	src := `package p;
use "std:string";
protected int main() {
    trace(string.clone("rune"));
    trace(string.compare("a", "b"), string.compare("b", "b"), string.compare("c", "b"));
    trace(string.contains("seafood", "foo"), string.contains("seafood", "bar"));
    trace(string.containsAny("failure", "ui"), string.containsAny("foo", ""));
    trace(string.count("cheese", "e"), string.count("five", ""));
    trace(string.equalFold("Go", "GO"));
    trace(string.hasPrefix("Gopher", "Go"), string.hasSuffix("Amigo", "go"));
    trace(string.index("chicken", "ken"), string.index("chicken", "dmr"));
    trace(string.indexAny("golang", "y"), string.indexAny("golang", "ly"));
    trace(string.lastIndex("go gopher", "go"), string.lastIndexAny("go gopher", "ordent"));
    trace(string.repeat("na", 2));
    trace(string.replace("oink oink oink", "k", "ky", 2));
    trace(string.replace("oink oink oink", "oink", "moo", -1));
    trace(string.replaceAll("oink oink oink", "oink", "moo"));
    trace(string.toLower("Gopher"), string.toUpper("Gopher"), string.toTitle("loud"));
    trace(string.toValidUTF8("a\tb", "?"));
    trace(string.trim("¡¡¡Hello, Gophers!!!", "!¡"));
    trace(string.trimLeft("xxhixx", "x"), string.trimRight("xxhixx", "x"));
    trace(string.trimPrefix("prefix-body", "prefix-"), string.trimSuffix("body.rsc", ".rsc"));
    trace(string.trimSpace("  hi  "), "|");
    return 0;
}
`
	out, code, err := run(t, src)
	if err != nil || code != 0 {
		t.Fatalf("err=%v code=%d", err, code)
	}
	want := `rune
-1 0 1
true false
true false
3 5
true
true true
4 -1
-1 2
3 8
nana
oinky oinky oink
moo moo moo
moo moo moo
gopher GOPHER LOUD
a	b
Hello, Gophers
hixx xxhi
body body
hi |
`
	if out != want {
		t.Errorf("output mismatch\ngot:\n%s\nwant:\n%s", out, want)
	}
}

// Positions are UTF-8 byte offsets, as in Go.
func TestStdStringByteOffsets(t *testing.T) {
	out, _, err := run(t, `package p;
use "std:string";
protected int main() {
    trace(string.index("héllo", "l"), string.indexAny("héllo", "é"), string.count("héllo", ""));
    return 0;
}`)
	if err != nil || out != "3 1 6\n" {
		t.Errorf("got %q, %v", out, err)
	}
}

func TestStdStringRuntimeErrors(t *testing.T) {
	_, _, err := run(t, "package p;\nuse \"std:string\";\nprotected int main() {\n    int n = -1;\n    trace(string.repeat(\"x\", n));\n    return 0;\n}")
	var re *runtime.Error
	if !errors.As(err, &re) || re.Diag.Code != diagnostics.RunNativeFailed || re.Diag.Span.Start.String() != "5:11" {
		t.Fatalf("expected ASX-RUN-004 at 5:11, got %v", err)
	}
	if !strings.Contains(re.Diag.Message, "string.repeat failed") || !strings.Contains(re.Diag.Message, "negative Repeat count") {
		t.Errorf("message = %q", re.Diag.Message)
	}
}

func TestFunctionFeatures(t *testing.T) {
	cases := []struct{ name, src, out string }{
		{"callback", `package p;
public int apply(int(int, int) op, int a, int b) { return op(a, b); }
public int mul(int a, int b) { return a * b; }
protected int main() {
    trace(apply(mul, 6, 7), apply((int a, int b) => a - b, 10, 4));
    return 0;
}`, "42 6\n"},
		{"nested and recursive", `package p;
protected int main() {
    private int fib(int n) {
        if (n < 2) { return n; }
        return fib(n - 1) + fib(n - 2);
    }
    trace(fib(15));
    return 0;
}`, "610\n"},
		{"mutual recursion with prototype", `package p;
protected int main() {
    private bool isEven(int n);
    private bool isOdd(int n) { if (n == 0) { return false; } return isEven(n - 1); }
    private bool isEven(int n) { if (n == 0) { return true; } return isOdd(n - 1); }
    trace(isEven(10), isOdd(7), isEven(3));
    return 0;
}`, "true true false\n"},
		{"top-level prototype", `package p;
public int twice(int x);
protected int main() { trace(twice(21)); return 0; }
public int twice(int x) { return x * 2; }`, "42\n"},
		{"returning functions", `package p;
public int(int) pick(string op) {
    private int dbl(int n) { return n * 2; }
    if (op == "double") { return dbl; }
    return (int n) => n * n;
}
protected int main() {
    trace(pick("double")(5), pick("square")(5));
    return 0;
}`, "10 25\n"},
		{"block lambda and void callbacks", `package p;
public void repeat(int times, void(int) body) {
    for (int i = 0; i < times; i++) { body(i); }
}
protected int main() {
    repeat(3, (int i) => { trace("tick", i); });
    repeat(2, (int i) => trace("tock", i));
    return 0;
}`, "tick 0\ntick 1\ntick 2\ntock 0\ntock 1\n"},
		{"function variables", `package p;
protected int main() {
    int(int) f = (int x) => x + 1;
    trace(f(1));
    f = (int x) => x * 10;
    trace(f(1));
    int(int)(int) adder = (int n) => (int x) => x + 2;
    trace(adder(0)(5));
    return 0;
}`, "2\n10\n7\n"},
		{"lambda early return", `package p;
protected int main() {
    int(int) abs = (int x) => { if (x < 0) { return -x; } return x; };
    trace(abs(-4), abs(4));
    return 0;
}`, "4 4\n"},
		{"nested function has its own frame", `package p;
protected int main() {
    int n = 1;
    private int f() { int n = 50; n++; return n; }
    trace(f(), f(), n);
    return 0;
}`, "51 51 1\n"},
		{"higher-order with std", `package p;
use "std:string";
public string each(string s, string(string) f) { return f(s); }
protected int main() {
    trace(each("rune", (string s) => string.toUpper(s)));
    return 0;
}`, "RUNE\n"},
		{"callee evaluated before arguments", `package p;
public int(int) get() { trace("callee"); return (int x) => x; }
public int arg() { trace("arg"); return 1; }
protected int main() { trace(get()(arg())); return 0; }`, "callee\narg\n1\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, _, err := run(t, c.src)
			if err != nil {
				t.Fatalf("runtime error: %v", err)
			}
			if out != c.out {
				t.Errorf("got %q, want %q", out, c.out)
			}
		})
	}
}

func TestLambdaRecursionDepthLimit(t *testing.T) {
	_, _, err := run(t, `package p;
public void loop() { (() => loop())(); }
protected int main() { loop(); return 0; }`)
	var re *runtime.Error
	if !errors.As(err, &re) || re.Diag.Code != diagnostics.RunCallDepth {
		t.Fatalf("expected ASX-RUN-001, got %v", err)
	}
}

// An error thrown deep in a recursion, through a try statement in every
// frame, unwinds in time linear in the depth. Recovering and re-raising
// the panic in every frame would take quadratic time (seconds, not
// milliseconds, at this depth).
func TestDeepUnwindIsLinear(t *testing.T) {
	for _, handler := range []string{
		"finally { int x = 0; }",
		"catch (RangeError e) { return 0; }", // a clause that does not match
	} {
		src := `package p;
public int down(int n) {
    try {
        if (n == 9500) {
            throw new Error("bottom");
        }
        return down(n + 1);
    } ` + handler + `
}
protected int main() {
    try {
        down(0);
    } catch (Error e) {
        trace(e);
    }
    return 0;
}`
		start := time.Now()
		out, _, err := run(t, src)
		if err != nil || out != "Error: bottom\n" {
			t.Fatalf("%s: out %q, err %v", handler, out, err)
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("%s: unwinding took %v", handler, d)
		}
	}
}
