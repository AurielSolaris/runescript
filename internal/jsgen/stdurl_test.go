package jsgen

import "testing"

func TestURLParity(t *testing.T) {
	var calls []call
	for _, s := range []string{"", "HTTPS://u:p@[::1]:8080/a%2Fb?q=a+b&q=c#one", "/foo?q=%2B%3D#", "a b+!*'()~", "?%71=x=y", "世界/🍎", "%FF", "%", "?q=%c0%af", "mailto:user@example.org"} {
		for _, method := range []string{"scheme", "authority", "path", "query", "fragment", "encode", "decode"} {
			calls = append(calls, call{"url", method, []any{s}})
		}
		calls = append(calls, call{"url", "param", []any{s, "q"}})
	}
	if compareCalls(t, calls) == 0 {
		t.Error("expected malformed input failures")
	}
}
