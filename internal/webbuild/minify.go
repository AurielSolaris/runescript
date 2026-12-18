package webbuild

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"path"

	"github.com/AurielSolaris/runescript/internal/jsopt"
)

// Minify dependencies first so import paths reflect their final bytes.
func minifyPages(builds []*pageBuild, common string, data []byte) (string, []byte, error) {
	old := common
	if common != "" {
		var err error
		data, _, err = jsopt.Minify(data, nil)
		if err != nil {
			return "", nil, err
		}
		hash := sha256.Sum256(data)
		common = fmt.Sprintf("common-%x.js", hash[:12])
	}
	cache := map[string][]byte{}
	for _, page := range builds {
		p := &page.output
		if p.RuntimeFile == "" {
			continue
		}
		runtime := cache[p.RuntimeFile]
		if runtime == nil {
			runtime = p.Runtime
			if old != "" {
				runtime = bytes.Replace(runtime, []byte(old), []byte(common), 1)
			}
			var err error
			runtime, _, err = jsopt.Minify(runtime, nil)
			if err != nil {
				return "", nil, err
			}
			cache[p.RuntimeFile] = runtime
		}
		hash := sha256.Sum256(runtime)
		file := fmt.Sprintf("runtime-%x.js", hash[:12])
		js := bytes.Replace(p.JS, []byte(p.RuntimeFile), []byte(file), 1)
		p.Runtime, p.RuntimeFile = runtime, file
		var err error
		p.JS, p.Map, err = jsopt.Minify(js, p.Map)
		if err != nil {
			return "", nil, err
		}
		if len(p.Map) > 0 {
			p.JS = append(p.JS, "//# sourceMappingURL="+path.Base(page.module)+".map\n"...)
		}
	}
	return common, data, nil
}
