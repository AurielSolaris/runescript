// Package uisource embeds the portable RuneScript UI package in the toolchain.
package uisource

import "embed"

//go:embed *.rsm
var Modules embed.FS
