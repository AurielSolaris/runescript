package main

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/AurielSolaris/runescript/internal/webbuild"
)

//go:embed starters/*
var starters embed.FS

func webCommand(args []string, stdout, stderr io.Writer) int {
	name := args[0]
	flags, _ := flags(name, stderr)
	args = args[1:]
	var template, chrome string
	var browser, open bool
	var port int
	switch name {
	case "init":
		if len(args) == 0 || args[0] != "web" {
			usageError(stderr, nil)
			return exitUsage
		}
		args = args[1:]
		flags.StringVar(&template, "template", "minimal", "")
	case "preview":
		flags.IntVar(&port, "port", 4173, "")
		flags.BoolVar(&open, "open", false, "")
	case "test":
		flags.BoolVar(&browser, "browser", false, "")
		flags.StringVar(&chrome, "chrome", os.Getenv("RUNE_CHROME"), "")
	}
	if help, err := parseFlags(flags, args, stdout); help {
		return 0
	} else if err != nil || flags.NArg() > 1 || name == "test" && !browser {
		usageError(stderr, err)
		return exitUsage
	}
	dir := flags.Arg(0)
	if dir == "" {
		dir = "."
		if name == "preview" {
			dir = "dist"
		}
	}
	var err error
	switch name {
	case "init":
		err = initWeb(dir, template)
		if err == nil {
			fmt.Fprintf(stdout, "Created %s web project in %s\n", template, dir)
		}
	case "preview":
		err = preview(dir, port, open, stderr)
	case "test":
		err = testBrowser(dir, chrome, stdout, stderr)
	}
	if err != nil {
		fmt.Fprintf(stderr, "runescript %s: %v\n", name, err)
		if name == "test" {
			return exitRuntimeError
		}
		return exitUsage
	}
	return 0
}

func initWeb(dir, template string) error {
	switch template {
	case "minimal", "dashboard", "docs", "desktop":
	default:
		return fmt.Errorf("unknown web template %q (minimal, dashboard, docs, desktop)", template)
	}
	files := [][2]string{{"main.rsc", template + ".rsc"}, {webbuild.Manifest, webbuild.Manifest}, {"public/index.html", "index.html"}, {"public/app.css", "app.css"}}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, file := range files {
		if _, err := root.Lstat(file[0]); err == nil {
			return fmt.Errorf("refusing to overwrite %s", file[0])
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if err := root.MkdirAll("public", 0755); err != nil {
		return err
	}
	for _, file := range files {
		data, err := starters.ReadFile("starters/" + file[1])
		if err != nil {
			return err
		}
		f, err := root.OpenFile(file[0], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func preview(dir string, port int, open bool, log io.Writer) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	ln, err := listen(port, true)
	if err != nil {
		return err
	}
	address := "http://" + ln.Addr().String() + "/"
	fmt.Fprintf(log, "runescript preview: serving %s at %s (Ctrl+C to stop)\n", dir, address)
	if open {
		openBrowser(address, log)
	}
	srv := &http.Server{Handler: http.FileServerFS(root.FS()), ReadHeaderTimeout: 5 * time.Second}
	return srv.Serve(ln)
}

func reportWebSize(dir string, w io.Writer) error {
	var total int64
	err := fs.WalkDir(os.DirFS(dir), ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		fmt.Fprintf(w, "%9d B  %s\n", info.Size(), file)
		return nil
	})
	if err == nil {
		fmt.Fprintf(w, "%9d B  total\n", total)
	}
	return err
}

// testBrowser runs the built site in a fresh profile. The probe is only
// served from the temporary site and never written to a production build.
func testBrowser(project, chrome string, out, log io.Writer) error {
	if chrome == "" {
		for _, cmd := range []string{"chromium", "chromium-browser", "google-chrome", "chrome-headless-shell"} {
			if file, err := exec.LookPath(cmd); err == nil {
				chrome = file
				break
			}
		}
	}
	if chrome == "" {
		return fmt.Errorf("set RUNE_CHROME or --chrome to a Chromium executable")
	}
	dir, err := os.MkdirTemp("", "runescript-browser-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	dist := filepath.Join(dir, "dist")
	var pages []string
	ds, err := webbuild.Build(project, dist, webbuild.Options{Version: Version, Notes: log, PageReport: func(page webbuild.PageReport) { pages = append(pages, page.Page) }})
	if err != nil {
		return err
	}
	if len(ds) > 0 {
		report(log, ds)
		return fmt.Errorf("compilation failed")
	}
	if len(pages) == 0 {
		return fmt.Errorf("no browser entries in %s", webbuild.Manifest)
	}
	ln, err := listen(0, true)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: http.FileServer(http.Dir(dist)), ReadHeaderTimeout: 5 * time.Second}
	defer srv.Close()
	go srv.Serve(ln)
	for i, page := range pages {
		file := filepath.Join(dist, filepath.FromSlash(page))
		html, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		const probe = `<script>
 let failed=false;
 addEventListener("error",()=>{failed=true;document.documentElement.removeAttribute("data-rs-ok")},true);
 addEventListener("unhandledrejection",()=>{failed=true;document.documentElement.removeAttribute("data-rs-ok")});
 addEventListener("load",()=>{if(!failed)document.documentElement.setAttribute("data-rs-ok","yes")});
 </script>`
		html = bytes.Replace(html, []byte(`<script type="module"`), []byte(probe+`<script type="module"`), 1)
		if err := os.WriteFile(file, html, 0644); err != nil {
			return err
		}
		address := url.URL{Scheme: "http", Host: ln.Addr().String(), Path: "/" + page}
		if page == "index.html" {
			address.Path = "/"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		cmd := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu", "--user-data-dir="+filepath.Join(dir, fmt.Sprint(i)), "--dump-dom", address.String())
		cmd.Stderr = log
		result, err := cmd.Output()
		cancel()
		if err != nil {
			return fmt.Errorf("%s: %w", page, err)
		}
		if !bytes.Contains(result, []byte(`data-rs-ok="yes"`)) {
			return fmt.Errorf("%s did not load cleanly", page)
		}
		fmt.Fprintf(out, "PASS %s\n", strings.TrimPrefix(page, "/"))
	}
	return nil
}
