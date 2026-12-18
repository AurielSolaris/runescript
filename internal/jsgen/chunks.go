package jsgen

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
)

// SplitRuntimes factors the intersection of linked page runtimes into one
// factory. Each page still gets fresh state, even if two page modules run
// in the same document. Identical runtimes are already content-deduplicated.
func SplitRuntimes(pages []*Output) (string, []byte) {
	if len(pages) < 2 || !slices.ContainsFunc(pages[1:], func(p *Output) bool { return p.RuntimeFile != pages[0].RuntimeFile }) {
		return "", nil
	}
	plan := shapedRuntime()
	common := slices.Clone(pages[0].selection)
	// A standard library section can include an object literal, mutable
	// encoders and initialization statements. Keep those together if the
	// selected methods or embedded Unicode tables differ.
	local := map[string]bool{}
	for _, p := range pages[1:] {
		for i, c := range plan.chunks {
			if p.selection[i] != pages[0].selection[i] && c.section != "" && c.section != "dom" && c.section != "extern" && c.section != "host" {
				local[c.section] = true
			}
			common[i] = common[i] && p.selection[i]
		}
		for _, key := range []string{"upper", "lower", "title", "fold"} {
			if p.tables[key] != pages[0].tables[key] {
				local["string"] = true
			}
		}
	}
	// Each facade supplies its own public API. Only bridge declarations
	// actually referenced across the factory boundary.
	api := false
	for i, c := range plan.chunks {
		if c.source == "  return {\n" {
			api = true
		}
		if api || local[c.section] {
			common[i] = false
		}
	}
	if !api {
		panic("jsgen: missing runtime export object")
	}
	var all []string
	imports := make([][]string, len(pages))
	for n, p := range pages {
		seen := map[string]bool{}
		for i, c := range plan.chunks {
			if !p.selection[i] || common[i] {
				continue
			}
			for _, j := range c.deps {
				key := plan.chunks[j].key
				if common[j] && !strings.Contains(key, ".") && !seen[key] {
					seen[key] = true
					imports[n] = append(imports[n], key)
					all = append(all, key)
				}
			}
		}
		slices.Sort(imports[n])
	}
	slices.Sort(all)
	shared := fillRuntime(pages[0].tables, renderRuntime(common)) +
		"  return { " + strings.Join(slices.Compact(all), ", ") + " };\n}\nexport { createRuntime, RuneScriptError };\n"
	sum := sha256.Sum256([]byte(shared))
	name := fmt.Sprintf("common-%x.js", sum[:12])
	for n, p := range pages {
		live := slices.Clone(p.selection)
		for i, shared := range common {
			if shared {
				live[i] = false
			}
		}
		src := fmt.Sprintf("import { createRuntime as base, RuneScriptError } from \"./%s\";\nfunction createRuntime() {\n  const { %s } = base();\n", name, strings.Join(imports[n], ", ")) +
			fillRuntime(p.tables, renderRuntime(live)) + "\nexport { createRuntime, RuneScriptError };\n"
		hash := sha256.Sum256([]byte(src))
		file := fmt.Sprintf("runtime-%x.js", hash[:12])
		// Both names have the same width, preserving source-map offsets.
		p.JS = bytes.Replace(p.JS, []byte(p.RuntimeFile), []byte(file), 1)
		p.RuntimeFile, p.Runtime = file, []byte(src)
	}
	return name, []byte(shared)
}
