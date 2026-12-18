---
section: "Guide"
title: "Markdown and URLs"
summary: "Markdown, URL components and escaping HTML."
order: 38
source: "docs/guide/44-markdown-url.md"
description: "Markdown and URLs — Markdown, URL components and escaping HTML."
---

Run [the example](https://github.com/AurielSolaris/runescript/blob/main/examples/content.rsc) with
`runescript run examples/content.rsc`.

```runescript
package content;
use "std:markdown";
use "std:url";

protected int main() {
    string link = "/docs?q=" + url.encode("A+B & C");
    trace(link);
    trace(url.param(link, "q"));
    trace(markdown.text("Hello **RuneScript**"));
    Array<string> titles = markdown.headings("# First\n## Next");
    trace(titles[1]);
    return 0;
}
```

The output is

```text
/docs?q=A%2BB%20%26%20C
A+B & C
Hello RuneScript
Next
```

## Rendering Markdown

All three functions accept a Markdown source string.

- `markdown.html(source)` returns an HTML fragment. For example,
  `markdown.html("# Intro")` returns `<h1 id="intro">Intro</h1>` followed by a newline.
- `markdown.text(source)` collects text from the document, including link
  labels and code. Block boundaries become line breaks.
- `markdown.headings(source)` returns an `Array<string>` of heading labels in
  document order, including repeated headings.

The parser supports CommonMark, GitHub-style tables, task lists,
strikethrough, automatic links, heading IDs and footnotes. The renderer
omits raw HTML and filters dangerous link destinations. Its result is a
string. DOM template interpolation displays it as text. Front matter
belongs to the static docs builder.

The Go interpreter can render input read at runtime. For JavaScript and web
builds, pass a string literal directly to each Markdown function. The
compiler evaluates it and emits only the result. Passing a variable produces
`ASX-TARGET-004`. This keeps the parser out of browser downloads.

## URL references

These functions accept runtime strings on both targets. For the reference
`HTTPS://example.org:8443/a%2Fb?q=hello+world#top`, the results are

| Function | Result |
|---|---|
| `url.scheme(s)` | `https` |
| `url.authority(s)` | `example.org:8443` |
| `url.path(s)` | `/a%2Fb` |
| `url.query(s)` | `q=hello+world` |
| `url.fragment(s)` | `top` |
| `url.param(s, "q")` | `hello world` |

Missing components return an empty string. Relative references work without
a base. Splitting a reference preserves escapes and does no validation.
The authority can include credentials. Avoid logging it.

Use `url.encode(value)` for a single component. Spaces become `%20` and
literal plus signs become `%2B`. Encoding a complete URL would also
escape its delimiters. `url.decode(value)` reverses percent encoding and
preserves literal plus signs.

`url.param(s, key)` reads the first matching query parameter, interpreting
plus signs as spaces in keys and values. A missing key and an empty value
both return an empty string. Malformed percent escapes or invalid UTF-8
encountered during decoding raise `ArgumentError`.

## Escaped HTML fragments

`std:html` works with runtime strings in the interpreter and JavaScript.
Run [the HTML example](https://github.com/AurielSolaris/runescript/blob/main/examples/html.rsc) with
`runescript run examples/html.rsc`.

```runescript
package demo;
use "std:html";

protected int main() {
    string label = "A & B";
    trace("<p title=" + html.attribute(label) + ">" + html.escape(label) + "</p>");
    trace(html.code("x < 10"));
    return 0;
}
```

The first line prints `<p title="A &amp; B">A &amp; B</p>`.
`escape` encodes HTML-sensitive characters. `attribute` also adds the
surrounding double quotes. `code` and `paragraph` escape their contents
and wrap them in the corresponding tags. These functions do not validate
URL schemes or sanitize scripts or CSS. In DOM templates, interpolate the
original text directly to avoid double escaping.
