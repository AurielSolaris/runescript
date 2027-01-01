// Package archiveio holds the shared host archive primitives.
package archiveio

import (
	"archive/zip"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// CheckName restricts entries to unambiguous relative paths.
func CheckName(name string) error {
	if !utf8.ValidString(name) || strings.ContainsAny(name, "\\:\x00") {
		return fmt.Errorf("invalid archive entry %q", name)
	}
	for _, part := range strings.Split(strings.TrimSuffix(name, "/"), "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("invalid archive entry %q", name)
		}
	}
	return nil
}

type ZIP struct {
	writer *zip.Writer
	names  map[string]bool
}

func NewZIP(w io.Writer) *ZIP {
	return &ZIP{zip.NewWriter(w), map[string]bool{}}
}
func (z *ZIP) claim(name string) error {
	if err := CheckName(name); err != nil {
		return err
	}
	key := strings.TrimSuffix(name, "/")
	if z.names[key] {
		return fmt.Errorf("duplicate archive entry %q", name)
	}
	z.names[key] = true
	return nil
}
func (z *ZIP) Add(name string, method uint16, data []byte) error {
	if err := z.claim(name); err != nil {
		return err
	}
	w, err := z.writer.CreateHeader(&zip.FileHeader{Name: name, Method: method})
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}
func (z *ZIP) Copy(entry *zip.File) error {
	if err := z.claim(entry.Name); err != nil {
		return err
	}
	return z.writer.Copy(entry)
}
func (z *ZIP) Close() error { return z.writer.Close() }
