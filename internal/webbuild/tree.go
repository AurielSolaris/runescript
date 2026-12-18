package webbuild

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/AurielSolaris/runescript/stdlib/markdown"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// buildTree mirrors a Markdown source tree without requiring front matter.
// Resolve links on AST nodes so fenced examples and inline code stay intact.
func buildTree(project *os.Root, stage string, cfg docsConfig, layout *template.Template, styles []string) error {
	sourceBase, err := url.Parse(cfg.SourceURL)
	if err != nil || cfg.SourceURL != "" && (sourceBase.Scheme != "https" || sourceBase.Host == "" || !strings.HasSuffix(cfg.SourceURL, "/")) {
		return fmt.Errorf("docs.sourceURL must be an HTTPS directory URL")
	}
	outputs := map[string]string{}
	used := map[string]bool{}
	var files []string
	err = fs.WalkDir(project.FS(), cfg.Content, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(name, ".md") {
			return nil
		}
		rel := strings.TrimPrefix(name, cfg.Content+"/")
		if !d.Type().IsRegular() || !validPath(rel, ".md") {
			return fmt.Errorf("invalid Markdown path %q", name)
		}
		dest := strings.TrimSuffix(rel, ".md") + ".html"
		if path.Base(rel) == "README.md" {
			dest = path.Join(path.Dir(rel), "index.html")
		}
		key := strings.ToLower(dest)
		if used[key] || strings.EqualFold(strings.Split(dest, "/")[0], generated) {
			return fmt.Errorf("duplicate or reserved docs output %s", dest)
		}
		if _, err := os.Lstat(filepath.Join(stage, filepath.FromSlash(dest))); !os.IsNotExist(err) {
			return fmt.Errorf("docs output conflicts with %s", dest)
		}
		used[key] = true
		outputs[rel] = dest
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no Markdown files under %s", cfg.Content)
	}
	md := markdown.New()
	for _, name := range files {
		src, err := project.ReadFile(path.Join(cfg.Content, name))
		if err != nil {
			return err
		}
		if !utf8.Valid(src) {
			return fmt.Errorf("%s: Markdown must be UTF-8", name)
		}
		dest := outputs[name]
		page := docsPage{chapterLink: chapterLink{URL: dest, Description: cfg.Description, Source: name}, IsIndex: dest == "index.html"}
		doc := md.Parser().Parse(text.NewReader(src))
		rewrite := func(raw []byte) []byte {
			u, err := url.Parse(string(raw))
			if err != nil || u.IsAbs() || u.Host != "" || u.Path == "" || strings.HasPrefix(u.Path, "/") {
				return raw
			}
			target := path.Join(path.Dir(name), u.Path)
			if local := outputs[target]; local != "" {
				u.Path = relativeURL(dest, local)
				u.RawPath = ""
			} else if cfg.SourceURL != "" {
				u.Path = target
				u.RawPath = ""
				u = sourceBase.ResolveReference(u)
			}
			return []byte(u.String())
		}
		ast.Walk(doc, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
			if enter {
				switch x := n.(type) {
				case *ast.Link:
					x.Destination = rewrite(x.Destination)
				case *ast.Image:
					x.Destination = rewrite(x.Destination)
				case *ast.Heading:
					label := string(x.Text(src))
					if x.Level == 1 && page.Title == "" {
						page.Title = label
					}
					if x.Level == 2 || x.Level == 3 {
						if v, ok := x.AttributeString("id"); ok {
							if id, ok := v.([]byte); ok {
								page.Headings = append(page.Headings, headingLink{string(id), label, x.Level})
							}
						}
					}
				}
			}
			return ast.WalkContinue, nil
		})
		if page.Title == "" {
			page.Title = cfg.Title
		}
		var body, out bytes.Buffer
		var tags strings.Builder
		if err := md.Renderer().Render(&body, src, doc); err != nil {
			return err
		}
		page.Content = template.HTML(body.String())
		writeStyleLinks(&tags, dest, styles)
		page.Styles = template.HTML(tags.String())
		if err := layout.Execute(&out, page); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := writeOutput(stage, dest, out.Bytes()); err != nil {
			return err
		}
	}
	return nil
}
