// Package html renders escaped HTML fragments without a DOM.
package html

import (
	_ "embed"
	"html"
)

//go:embed runtime.js
var Runtime string

func Escape(text string) string    { return html.EscapeString(text) }
func Attribute(text string) string { return `"` + Escape(text) + `"` }
func Paragraph(text string) string { return "<p>" + Escape(text) + "</p>" }
func Code(text string) string      { return "<code>" + Escape(text) + "</code>" }
