//go:build js && wasm

// Command runescript-wasm runs a staged RuneScript program in the browser.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/runtime"
	"github.com/AurielSolaris/runescript/internal/term"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "runescript: expected a program path")
		return 2
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "runescript: %v\n", err)
		return 2
	}
	color := term.Color(term.Auto, os.Stderr)
	report := func(diags []*diagnostics.Diagnostic) {
		for _, d := range diags {
			fmt.Fprint(os.Stderr, diagnostics.RenderColor(d, color))
		}
	}
	code, diags, err := driver.RunInput(driver.Input{
		Path: args[0], Dir: dir, Args: args[1:],
		Stdin: os.Stdin, Stderr: os.Stderr, Notes: os.Stderr, Color: color,
		Warnings: driver.WarningPolicy{Report: report},
	}, os.Stdout)
	if len(diags) > 0 {
		report(diags)
		return 1
	}
	if err != nil {
		var fault *runtime.Error
		if errors.As(err, &fault) {
			report([]*diagnostics.Diagnostic{fault.Diag})
			return 1
		}
		fmt.Fprintf(os.Stderr, "runescript: %v\n", err)
		return 2
	}
	return code
}
