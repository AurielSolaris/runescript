package url

import "testing"

func TestComponents(t *testing.T) {
	raw := "HTTPS://[::1]:80/a%2Fb?q=one+two%2B&q=3#here"
	if got := Parse(raw); got != (Reference{"https", "[::1]:80", "/a%2Fb", "q=one+two%2B&q=3", "here"}) {
		t.Error(got)
	}
	if got, ok := Param(raw, "q"); !ok || got != "one two+" {
		t.Error(got)
	}
	for _, s := range []string{"a+b c", "%?#&", "雪", ""} {
		if got, ok := Decode(Encode(s)); !ok || got != s {
			t.Error(got)
		}
	}
	for _, s := range []string{"%", "%0Z", "%FF"} {
		if _, ok := Decode(s); ok {
			t.Error(s)
		}
	}
}
