package markdown

import (
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	source := "# **Intro**\n\n# Intro\n\n<script>alert(1)</script>\n\n[bad](javascript:alert(1))\n\n|a|b|\n|---|---|\n|1|2|\n\n- [x] ok\n\n~~~js\n<code>\n~~~"
	html := HTML(source)
	for _, fragment := range []string{`id="intro"`, `id="intro-1"`, "<table>", `type="checkbox"`, "&lt;code&gt;"} {
		if !strings.Contains(html, fragment) {
			t.Errorf("missing %q in %s", fragment, html)
		}
	}
	if strings.Contains(html, "<script") || strings.Contains(html, "javascript:") {
		t.Error(html)
	}
	if got := strings.Join(Extract(source, true), "|"); got != "Intro|Intro" {
		t.Error(got)
	}
	if got := Text("A [label](https://example.org) and **bold**\n\nSecond"); got != "A label and bold\nSecond" {
		t.Error(got)
	}
}
