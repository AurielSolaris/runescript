package archiveio

import (
	"bytes"
	"testing"
)

func TestArchiveRoundTrips(t *testing.T) {
	entries := []Entry{{"a/hello", []byte{0, 128, 255}}, {"empty", nil}}
	formats := map[string]struct {
		pack   func([]Entry) ([]byte, error)
		unpack func([]byte) ([]Entry, error)
	}{"zip": {PackZIP, UnpackZIP}, "tar": {PackTAR, UnpackTAR}}
	for name, f := range formats {
		t.Run(name, func(t *testing.T) {
			data, err := f.pack(entries)
			if err != nil {
				t.Fatal(err)
			}
			again, err := f.pack(entries)
			if err != nil || !bytes.Equal(data, again) {
				t.Fatalf("nondeterministic archive: %v", err)
			}
			compressed, err := Gzip(data)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := Gunzip(compressed)
			if err != nil || !bytes.Equal(data, decoded) {
				t.Fatalf("gzip round trip: %v", err)
			}
			out, err := f.unpack(decoded)
			if err != nil || len(out) != len(entries) {
				t.Fatalf("unpack = %v, %v", out, err)
			}
			for i, e := range entries {
				if out[i].Name != e.Name || !bytes.Equal(out[i].Data, e.Data) {
					t.Fatalf("entry %d = %#v", i, out[i])
				}
			}
			if _, err := f.pack([]Entry{entries[0], entries[0]}); err == nil {
				t.Fatal("duplicate was accepted")
			}
			if _, err := f.unpack(data[:len(data)/2]); err == nil {
				t.Fatal("truncated archive was accepted")
			}
		})
	}
}
func TestArchiveNameValidation(t *testing.T) {
	for _, name := range []string{"", "/tmp/a", "../a", "a/../b", "a//b", "a/./b", "a/", "C:/a", "a\\b", "a\x00b"} {
		if err := CheckEntry(name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}
