// Package markdown provides the Markdown dialect shared by RuneScript and the docs builder.
package markdown

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// New keeps raw HTML and dangerous link destinations disabled.
func New() goldmark.Markdown {
	return goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote), goldmark.WithParserOptions(parser.WithAutoHeadingID()))
}

func HTML(source string) string {
	var b bytes.Buffer
	if err := New().Convert([]byte(source), &b); err != nil {
		panic(err)
	}
	return b.String()
}

// Extract walks visible text in document order. Heading labels omit inline markup.
func Extract(source string, headingsOnly bool) []string {
	src := []byte(source)
	doc := New().Parser().Parse(text.NewReader(src))
	lines := []string{}
	var line strings.Builder
	flush := func() {
		if s := strings.TrimSpace(line.String()); s != "" {
			lines = append(lines, s)
		}
		line.Reset()
	}
	inHeading := false
	ast.Walk(doc, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if n.Type() == ast.TypeBlock {
			flush()
		}
		if _, ok := n.(*ast.Heading); ok {
			inHeading = enter
		}
		if !enter || headingsOnly && !inHeading {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Text:
			line.Write(v.Segment.Value(src))
			if v.SoftLineBreak() || v.HardLineBreak() {
				flush()
			}
		case *ast.String:
			line.Write(v.Value)
		case *ast.AutoLink:
			line.Write(v.Label(src))
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			line.Write(n.Lines().Value(src))
		}
		return ast.WalkContinue, nil
	})
	flush()
	return lines
}

func Text(source string) string { return strings.Join(Extract(source, false), "\n") }
