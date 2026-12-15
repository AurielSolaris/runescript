//go:build runescript_gfx && cgo

// Package main bundles Snake and the RuneScript desktop runtime in one executable.
package main

import (
	_ "embed"
	"fmt"
	"os"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/driver"
)

//go:embed snake.rsc
var snake []byte

func main() {
	code, diags, err := driver.RunInput(driver.Memory("snake.rsc", snake), os.Stdout)
	for _, d := range diags {
		fmt.Fprint(os.Stderr, diagnostics.Render(d))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(diags) != 0 {
		os.Exit(1)
	}
	os.Exit(code)
}
