// Package jsopt minifies generated ES modules without resolving user imports.
package jsopt

import (
	"bytes"
	"encoding/base64"
	"fmt"

	"github.com/evanw/esbuild/pkg/api"
)

// Minify composes any RuneScript map through the transform. Callers append the
// external map URL after computing the final asset name.
func Minify(source, sourceMap []byte) ([]byte, []byte, error) {
	options := api.TransformOptions{
		Loader: api.LoaderJS, Format: api.FormatESModule,
		MinifyWhitespace: true, MinifyIdentifiers: true, MinifySyntax: true,
	}
	if len(sourceMap) > 0 {
		options.Sourcemap = api.SourceMapExternal
		if i := bytes.LastIndex(source, []byte("\n//# sourceMappingURL=")); i >= 0 {
			source = source[:i]
		}
		source = append(bytes.Clone(source), "\n//# sourceMappingURL=data:application/json;base64,"+base64.StdEncoding.EncodeToString(sourceMap)+"\n"...)
	}
	result := api.Transform(string(source), options)
	if len(result.Errors) > 0 {
		return nil, nil, fmt.Errorf("minify JavaScript: %s", result.Errors[0].Text)
	}
	return result.Code, result.Map, nil
}
