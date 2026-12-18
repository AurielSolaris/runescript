package html

import "testing"

func TestEscaping(t *testing.T) {
	const raw = `<b x="'">&雪`
	const safe = `&lt;b x=&#34;&#39;&#34;&gt;&amp;雪`
	if Escape(raw) != safe || Attribute(raw) != `"`+safe+`"` || Paragraph(raw) != "<p>"+safe+"</p>" || Code(raw) != "<code>"+safe+"</code>" {
		t.Fatal(Escape(raw))
	}
}
