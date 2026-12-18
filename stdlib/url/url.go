// Package url handles escaped URL references without a browser or base URL.
package url

import (
	_ "embed"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

//go:embed runtime.js
var Runtime string

func Encode(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

func Decode(s string) (string, bool) {
	v, err := url.PathUnescape(s)
	return v, err == nil && utf8.ValidString(v)
}

// Match the five RFC 3986 components without normalizing the original spelling.
var parts = regexp.MustCompile(`(?s)^(?:([a-zA-Z][a-zA-Z0-9+.\-]*):)?(?://([^/?#]*))?([^?#]*)(?:\?([^#]*))?(?:#(.*))?$`)

type Reference struct{ Scheme, Authority, Path, Query, Fragment string }

func Parse(s string) Reference {
	m := parts.FindStringSubmatch(s)
	return Reference{strings.ToLower(m[1]), m[2], m[3], m[4], m[5]}
}

func Param(s, key string) (string, bool) {
	for _, pair := range strings.Split(Parse(s).Query, "&") {
		if pair == "" {
			continue
		}
		k, v, _ := strings.Cut(pair, "=")
		name, ok := Decode(strings.ReplaceAll(k, "+", " "))
		if !ok {
			return "", false
		}
		if name == key {
			return Decode(strings.ReplaceAll(v, "+", " "))
		}
	}
	return "", true
}
