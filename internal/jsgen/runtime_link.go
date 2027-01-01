package jsgen

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
)

const runtimeExport = "export."

var (
	runtimeDecl       = regexp.MustCompile(`^  (?:async function|function|class|const|let) ([A-Za-z_$][\w$]*)`)
	runtimeMember     = regexp.MustCompile(`^    ([A-Za-z_$][\w$]*)[:(,]`)
	runtimeIdentifier = regexp.MustCompile(`[A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*)*`)
	runtimeObjects    = map[string]string{
		"  const string = {": "string", "  const math = {": "math",
		"  const io = {": "io", "  const process$ = {": "process",
		"  const fs = {": "fs", "  const json = {": "json",
		"  std.time = {": "time", "  std.csv = {": "csv", "  std.matrix = {": "matrix", "  std.simd = {": "simd",
		"  std.html = {": "html", "  std.url = {": "url", "  std.semver = {": "semver", "  return {": runtimeExport,
	}
	shapedRuntime = sync.OnceValue(parseRuntime)
)

type runtimeChunk struct {
	section string
	key     string // empty for scaffolding, named for a declaration or member
	source  string
	deps    []int
}

type runtimePlan struct {
	chunks []runtimeChunk
	names  map[string]int
}

// runtime.js uses one declaration per line at two spaces within createRuntime,
// and one member per line at four spaces in the linked objects. Declarations
// and members can have multiline bodies. The path package builds its methods
// dynamically and keeps the whole package as a unit.
func parseRuntime() runtimePlan {
	var chunks []runtimeChunk
	var section, key, object string
	var body strings.Builder
	flush := func(next string) {
		if body.Len() > 0 {
			chunks = append(chunks, runtimeChunk{section: section, key: key, source: body.String()})
			body.Reset()
		}
		key = next
	}
	for _, line := range strings.SplitAfter(runtimeJS, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "//@section "):
			flush("")
			section = strings.TrimPrefix(trimmed, "//@section ")
		case trimmed == "//@end":
			flush("")
			section = ""
		default:
			header := strings.TrimRight(line, "\r\n")
			if object != "" {
				switch {
				case header == "  };":
					flush("")
					object = ""
				case strings.HasPrefix(header, "    ") && !strings.HasPrefix(header, "     ") &&
					trimmed != "" && !strings.HasPrefix(trimmed, "//") && !strings.HasPrefix(trimmed, "}"):
					member := runtimeMember.FindStringSubmatch(header)
					if member == nil {
						panic(fmt.Sprintf("jsgen: unrecognized runtime member: %s", header))
					}
					if object == runtimeExport {
						flush(runtimeExport + member[1])
					} else {
						flush(object + "." + member[1])
					}
				}
			} else if name := runtimeObjects[header]; name != "" {
				flush("")
				object = name
			} else if decl := runtimeDecl.FindStringSubmatch(header); decl != nil {
				flush(decl[1])
			} else if header == "  /*@F32STR@*/" {
				flush("f32str")
			} else if strings.HasPrefix(header, "  ") && !strings.HasPrefix(header, "   ") &&
				trimmed != "" && !strings.HasPrefix(trimmed, "//") && !strings.ContainsAny(trimmed[:1], "}]);") {
				flush("")
			}
			body.WriteString(line)
		}
	}
	flush("")

	names := make(map[string]int)
	for i, c := range chunks {
		if c.key == "" {
			continue
		}
		if _, duplicate := names[c.key]; duplicate {
			panic("jsgen: duplicate runtime definition " + c.key)
		}
		names[c.key] = i
	}
	for i := range chunks {
		add := func(name string) {
			if dependency, ok := names[name]; ok && dependency != i {
				chunks[i].deps = append(chunks[i].deps, dependency)
			}
		}
		for _, line := range strings.Split(chunks[i].source, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, ref := range runtimeIdentifier.FindAllString(line, -1) {
				add(ref)
				if head, _, ok := strings.Cut(ref, "."); ok {
					add(head)
				}
			}
		}
	}
	return runtimePlan{chunks, names}
}

// selectedRuntime resolves only the runtime entries referenced by the emitter and
// module API. References are conservatively recognized as identifier tokens,
// even inside strings or template literals. Qualified std references such as
// fs.readChunk also keep the corresponding method. Definitions stay in source
// order, including initializers with dependencies on previous declarations.
func selectedRuntime(sections, helpers, methods map[string]bool) []bool {
	plan := shapedRuntime()
	var queue []int
	live := make([]bool, len(plan.chunks))
	enqueue := func(i int) {
		section := plan.chunks[i].section
		if !live[i] && (section == "" || sections[section]) {
			live[i] = true
			queue = append(queue, i)
		}
	}
	for i, c := range plan.chunks {
		if c.key == "" {
			enqueue(i)
		}
	}
	root := func(name string) {
		i, ok := plan.names[name]
		if !ok {
			panic("jsgen: unknown runtime entry " + name)
		}
		if section := plan.chunks[i].section; section != "" && !sections[section] {
			panic("jsgen: runtime entry " + name + " requires section " + section)
		}
		enqueue(i)
	}
	root(runtimeExport + "run")
	root(runtimeExport + "RSError")
	for helper := range helpers {
		root(runtimeExport + helper)
	}
	for method := range methods {
		if !strings.HasPrefix(method, "path.") {
			root(method)
		}
	}
	for next := 0; next < len(queue); next++ {
		for _, dependency := range plan.chunks[queue[next]].deps {
			enqueue(dependency)
		}
	}
	return live
}

func renderRuntime(live []bool) string {
	var out strings.Builder
	for i, c := range shapedRuntime().chunks {
		if live[i] {
			out.WriteString(c.source)
		}
	}
	return out.String()
}
