package runtime_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/ir"
	"github.com/AurielSolaris/runescript/internal/runtime"
	"github.com/AurielSolaris/runescript/stdlib"
)

func scalarProgram(t testing.TB, src string) *ir.Program {
	t.Helper()
	info, diags := driver.Check([]byte(src))
	if len(diags) != 0 {
		t.Fatalf("check: %v", diags)
	}
	p := ir.Lower(info)
	if err := ir.Verify(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRegisterVM(t *testing.T) {
	p := scalarProgram(t, `package p;

public int leaf(int x, int y) { return x * 10 + y; }

public int visit(int n) {
    int result = 0;
    for (int i = 0; i < n; i++) {
        if (i == 1) { continue; }
        int j = 0;
        while (j < 4) {
            j++;
            if (j == 2) { break; }
            result += leaf(i, j);
        }
    }
    return result;
}

public int recoverInClosure(int x) {
    try { return visit(x); }
    finally { trace("fallback"); }
}
public int callThroughClosure(int x) { return recoverInClosure(x); }

public int fault(int x) { return leaf(9, 5 / x); }
public int relay(int x) { return leaf(8, fault(x)); }
public int recur(int n) {
    if (n == 0) { return 1; }
    return (n + 1) * recur(n - 1);
}

public float32 rounded(float32 x) { return -(x + 1); }
public int64 wide(uint64 a) {
    if (a > 1) { return (int64) (a - 18446744073709551614); }
    return 0;
}
public bool absent(int x) { return x.isNull || fault(x) == 0; }
public int nullFault(int x) { return x + 1; }
public bool floatOrdering(float64 zero) {
    float64 nan = zero / zero;
    return nan != nan && !(nan == nan) && !(nan < zero) && !(nan >= zero) && -zero == zero;
}
public bool integerOrdering(uint64 u, uint64 v, int64 x, int64 y) {
    return u > v && u / v > v && x < y;
}

protected int main() {
    trace(visit(4), recur(4), callThroughClosure(3));
    trace(rounded((float32) 16777216), wide(18446744073709551615));
    trace(absent(int.null));
    trace(floatOrdering(0.0), integerOrdering(18446744073709551615, 2, -1, 1));
    try { trace(relay(0)); }
    catch (RangeError e) { trace(e.errorID, e.message); }
    try { trace(nullFault(int.null)); }
    catch (TypeError e) { trace(e.errorID, e.message); }
    trace(relay(5));
    return 0;
}
`)
	const want = `fallback
53 120 22
-16777216 1
true
true true
3 integer division by zero
13 operation requires a non-null value
171
`
	var out strings.Builder
	code, err := runtime.RunRegisterEnv(p, stdlib.NewEnv(&out, io.Discard, nil, nil))
	if code != 0 || err != nil || out.String() != want {
		t.Fatalf("register VM output %q, exit %d, error %v", out.String(), code, err)
	}
}

func TestRegisterFaultSite(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"null", "int n; return n + 1;"},
		{"generic overflow", "int n = 2147483647; return n + 1;"},
		{"fixed overflow", "uint64 n = 18446744073709551615; uint64 m = n + 1; return (int) m;"},
		{"division overflow", "int64 n = -9223372036854775808; int64 m = n / -1; return (int) m;"},
		{"call depth", "return recurse(0);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := scalarProgram(t, "package p;\npublic int recurse(int n) { return recurse(n + 1); }\nprotected int main() { "+tc.body+" }\n")
			env := func() *stdlib.Env { return stdlib.NewEnv(io.Discard, io.Discard, nil, nil) }
			_, ref := runtime.RunEnv(p, env())
			_, got := runtime.RunRegisterEnv(p, env())
			var fault *runtime.Error
			if !errors.As(got, &fault) || ref == nil || got.Error() != ref.Error() {
				t.Fatalf("register VM error %v, reference %v", got, ref)
			}
		})
	}
}

func BenchmarkRegisterPrototype(b *testing.B) {
	for _, work := range []struct {
		name, src string
		want      int
	}{
		{"loop", `package p;
protected int main() {
    int total = 0;
    for (int i = 0; i < 1000000; i++) { total += 1; }
    return total;
}`, 1000000},
		{"calls", `package p;
public int step(int n) { return n + 1; }
protected int main() {
    int total = 0;
    for (int i = 0; i < 1000000; i++) { total = step(total); }
    return total;
}`, 1000000},
	} {
		b.Run(work.name, func(b *testing.B) {
			p := scalarProgram(b, work.src)
			env := stdlib.NewEnv(io.Discard, io.Discard, nil, nil)
			for _, engine := range []struct {
				name string
				run  func(*ir.Program, *stdlib.Env) (int, error)
			}{
				{"closure", runtime.RunCompiledEnv},
				{"register", runtime.RunRegisterEnv},
			} {
				b.Run(engine.name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						code, err := engine.run(p, env)
						if code != work.want || err != nil {
							b.Fatalf("exit %d, error %v", code, err)
						}
					}
				})
			}
		})
	}
}
