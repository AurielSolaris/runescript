package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebCLI(t *testing.T) {
	for _, template := range []string{"minimal", "docs", "dashboard", "desktop"} {
		t.Run(template, func(t *testing.T) {
			dir := t.TempDir()
			var out, log strings.Builder
			run := func(args ...string) int { out.Reset(); log.Reset(); return cli(args, &out, &log) }
			if run("init", "web", "--template", template, dir) != 0 {
				t.Fatal(log.String())
			}
			if run("init", "web", dir) == 0 || !strings.Contains(log.String(), "overwrite") {
				t.Fatal("did not protect existing project")
			}
			t.Chdir(dir)
			if run("build", "--target", "web", "-Werror", "--analyze") != 0 {
				t.Fatal(log.String())
			}
			if !strings.Contains(out.String(), "index.html (main.rsc)") || !strings.Contains(out.String(), " B  total") {
				t.Fatal(out.String())
			}
			files, _ := filepath.Glob("dist/__runescript/runtime-*.js")
			if len(files) != 1 {
				t.Fatal(files)
			}
			runtime, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(runtime), "devSession") || template == "minimal" && (strings.Contains(string(runtime), "routerMount") || strings.Contains(string(runtime), "domEffect")) {
				t.Fatal("unused runtime code")
			}
			if os.Getenv("RUNE_CHROME") != "" && run("test", "--browser") != 0 {
				t.Fatal(log.String())
			}
		})
	}
}
