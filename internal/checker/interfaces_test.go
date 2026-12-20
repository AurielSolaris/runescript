package checker

import (
	"strings"
	"testing"
)

func TestConcreteInterfaceRejections(t *testing.T) {
	const drawable = "public interface Drawable<int> { void draw(int x); }"
	const text = "public interface Drawable<string> { void draw(string x); }"
	cases := []struct{ name, declarations, body, diagnostic string }{
		{"unbound type parameter", "public interface Drawable<T> { void draw(T x); }", "", "unknown type 'T'"},
		{"missing variant", drawable, "    Drawable<bool> shape;", "no interface variant Drawable<bool> is declared"},
		{"unspecialized use", drawable, "    Drawable shape;", "needs one declared concrete variant"},
		{"alias duplicates variant", drawable + " public interface Drawable<sint> {}", "", "already declared"},
		{"missing implementation", drawable + " public class Shape implements Drawable<int> {}", "", "must provide a public method"},
		{"private implementation", drawable + " public class Shape implements Drawable<int> { private void draw(int x) {} }", "", "must provide a public method"},
		{"wrong parameter", drawable + " public class Shape implements Drawable<int> { public void draw(string x) {} }", "", "must have type"},
		{"wrong result", drawable + " public class Shape implements Drawable<int> { public int draw(int x) { return x; } }", "", "must have type"},
		{"no implicit conformance", drawable + " public class Shape { public void draw(int x) {} }", "    Drawable<int> shape = new Shape();", "Cannot assign"},
		{"no cross-variant assignment", drawable + text, "    Drawable<int> number; Drawable<string> words = number;", "Cannot assign"},
		{"no variant construction", drawable, "    Drawable<int> shape = new Drawable<int>();", "'new' creates objects of classes"},
		{"implements a class", "public class A {} public class B implements A {}", "", "not an interface variant"},
		{"extends an interface", drawable + " public class Shape extends Drawable<int> {}", "", "use implements"},
		{"duplicate implementation", drawable + " public class Shape implements Drawable<int>, Drawable<sint> { public void draw(int x) {} }", "", "more than once"},
		{"static contract method lookup", drawable, "    Drawable<int> d; d.missing();", "no method"},
		{"recursive variant selector", "public interface Drawable<Drawable<int>> {}", "", "no interface variant Drawable<int> is declared"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diags := check(t, classProgram(tc.declarations, tc.body))
			for _, diag := range diags {
				if strings.Contains(diag.Message, tc.diagnostic) {
					return
				}
			}
			t.Errorf("got %v, want diagnostic containing %q", diags, tc.diagnostic)
		})
	}
}
