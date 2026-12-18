package webbuild

import (
	"bytes"
	"regexp"

	"golang.org/x/net/html"
)

var mountID = regexp.MustCompile(`^#[a-zA-Z_][a-zA-Z0-9_-]*$`)

// Keep the authored document byte-for-byte outside a single empty mount.
// Reparse the result to reject ambiguous IDs, inert templates, parser repairs
// (such as implicit tbody), and text that would change on a round trip.
func mountHTML(source *[]byte, selector string, root *html.Node) bool {
	if !mountID.MatchString(selector) {
		return false
	}
	id := selector[1:]
	z := html.NewTokenizer(bytes.NewReader(*source))
	pos, insert := 0, -1
	var tag string
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		pos += len(z.Raw())
		if kind != html.StartTagToken {
			continue
		}
		token := z.Token()
		for _, a := range token.Attr {
			if a.Key != "id" || a.Val != id {
				continue
			}
			if insert >= 0 {
				return false
			}
			switch token.Data {
			case "div", "main", "section", "article", "aside":
			default:
				return false
			}
			tag, insert = token.Data, pos
		}
	}
	if insert < 0 || !bytes.HasPrefix((*source)[insert:], []byte("</"+tag+">")) {
		return false
	}
	var rendered, actual bytes.Buffer
	if html.Render(&rendered, root) != nil {
		return false
	}
	data := bytes.Join([][]byte{(*source)[:insert], rendered.Bytes(), (*source)[insert:]}, nil)
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return false
	}
	var found *html.Node
	for n := range doc.Descendants() {
		for _, a := range n.Attr {
			if a.Key != "id" || a.Val != id {
				continue
			}
			if found != nil || n.Data != tag || n.Namespace != "" {
				return false
			}
			for p := range n.Ancestors() {
				if p.Data == "template" || p.Namespace != "" {
					return false
				}
			}
			found = n
		}
	}
	if found == nil || found.FirstChild == nil || found.FirstChild != found.LastChild || html.Render(&actual, found.FirstChild) != nil || !bytes.Equal(actual.Bytes(), rendered.Bytes()) {
		return false
	}
	*source = data
	return true
}
