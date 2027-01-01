package archiveio

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"strings"
)

const MaxBytes = 16 << 20
const MaxEntries = 4096

type Entry struct {
	Name string
	Data []byte
}

func CheckEntry(name string) error {
	if strings.HasSuffix(name, "/") {
		return fmt.Errorf("expected a regular archive entry, got %q", name)
	}
	return CheckName(name)
}

type limitedWriter struct{ buffer bytes.Buffer }

func (w *limitedWriter) Write(p []byte) (int, error) {
	if len(p) > MaxBytes-w.buffer.Len() {
		return 0, fmt.Errorf("archive exceeds the %d byte limit", MaxBytes)
	}
	return w.buffer.Write(p)
}
func read(r io.Reader, limit int) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("expanded archive exceeds the %d byte limit", MaxBytes)
	}
	return data, nil
}
func checkSizes(entries []Entry) error {
	if len(entries) > MaxEntries {
		return fmt.Errorf("archive exceeds the %d entry limit", MaxEntries)
	}
	total := 0
	for _, e := range entries {
		if err := CheckEntry(e.Name); err != nil {
			return err
		}
		if len(e.Data) > MaxBytes-total {
			return fmt.Errorf("archive payload exceeds the %d byte limit", MaxBytes)
		}
		total += len(e.Data)
	}
	return nil
}
func PackZIP(entries []Entry) ([]byte, error) {
	if err := checkSizes(entries); err != nil {
		return nil, err
	}
	var output limitedWriter
	z := NewZIP(&output)
	for _, e := range entries {
		if err := z.Add(e.Name, zip.Deflate, e.Data); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return output.buffer.Bytes(), nil
}
func PackTAR(entries []Entry) ([]byte, error) {
	if err := checkSizes(entries); err != nil {
		return nil, err
	}
	var output limitedWriter
	t := tar.NewWriter(&output)
	names := map[string]bool{}
	for _, e := range entries {
		if err := checkTarName(e.Name); err != nil {
			return nil, err
		}
		if names[e.Name] {
			return nil, fmt.Errorf("duplicate archive entry %q", e.Name)
		}
		names[e.Name] = true
		header := &tar.Header{Name: e.Name, Size: int64(len(e.Data)), Mode: 0o644, Typeflag: tar.TypeReg, Format: tar.FormatUSTAR}
		if err := t.WriteHeader(header); err != nil {
			return nil, err
		}
		if _, err := t.Write(e.Data); err != nil {
			return nil, err
		}
	}
	if err := t.Close(); err != nil {
		return nil, err
	}
	return output.buffer.Bytes(), nil
}

type entriesReader struct {
	entries []Entry
	names   map[string]bool
	total   int
}

func (r *entriesReader) add(name string, f io.Reader) error {
	if err := CheckEntry(name); err != nil {
		return err
	}
	if r.names[name] {
		return fmt.Errorf("duplicate archive entry %q", name)
	}
	if len(r.entries) == MaxEntries {
		return fmt.Errorf("archive exceeds the %d entry limit", MaxEntries)
	}
	data, err := read(f, MaxBytes-r.total)
	if err != nil {
		return err
	}
	r.names[name] = true
	r.total += len(data)
	r.entries = append(r.entries, Entry{name, data})
	return nil
}
func UnpackZIP(data []byte) ([]Entry, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("archive exceeds the %d byte limit", MaxBytes)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	r := entriesReader{names: map[string]bool{}}
	for _, entry := range z.File {
		if !entry.Mode().IsRegular() {
			return nil, fmt.Errorf("unsupported ZIP entry type for %q", entry.Name)
		}
		f, err := entry.Open()
		if err != nil {
			return nil, err
		}
		if err := errors.Join(r.add(entry.Name, f), f.Close()); err != nil {
			return nil, err
		}
	}
	return r.entries, nil
}
func checkTarName(name string) error {
	if len(name) > 100 {
		return fmt.Errorf("USTAR entry name exceeds 100 bytes")
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 32 || name[i] > 126 {
			return fmt.Errorf("USTAR entry names must use printable ASCII")
		}
	}
	return nil
}

func UnpackTAR(data []byte) ([]Entry, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("archive exceeds the %d byte limit", MaxBytes)
	}
	if len(data) < 1024 || !bytes.Equal(data[len(data)-1024:], make([]byte, 1024)) {
		return nil, fmt.Errorf("missing USTAR end blocks")
	}
	t := tar.NewReader(bytes.NewReader(data))
	r := entriesReader{names: map[string]bool{}}
	for {
		h, err := t.Next()
		if err == io.EOF {
			return r.entries, nil
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag != tar.TypeReg || h.Format != tar.FormatUSTAR {
			return nil, fmt.Errorf("unsupported TAR entry type for %q", h.Name)
		}
		if err := checkTarName(h.Name); err != nil {
			return nil, err
		}
		if err := r.add(h.Name, t); err != nil {
			return nil, err
		}
	}
}
func Gzip(data []byte) ([]byte, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("payload exceeds the %d byte limit", MaxBytes)
	}
	var output limitedWriter
	w := gzip.NewWriter(&output)
	_, err := w.Write(data)
	err = errors.Join(err, w.Close())
	return output.buffer.Bytes(), err
}
func Gunzip(data []byte) ([]byte, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("archive exceeds the %d byte limit", MaxBytes)
	}
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	out, err := read(r, MaxBytes)
	return out, errors.Join(err, r.Close())
}
