package androidbuild

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestAddDEXPreservesResourceEntries(t *testing.T) {
	dir := t.TempDir()
	for _, duplicate := range []bool{false, true} {
		source := filepath.Join(dir, "source.apk")
		var archive bytes.Buffer
		z := zip.NewWriter(&archive)
		f, err := z.CreateHeader(&zip.FileHeader{Name: "resources.arsc", Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte("resource table")); err != nil {
			t.Fatal(err)
		}
		if duplicate {
			if _, err := z.Create("classes.dex"); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(source, archive.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}

		output := filepath.Join(dir, "unsigned.apk")
		err = addCode(source, output, [][]byte{[]byte("native DEX"), []byte("secondary DEX")}, nil)
		if duplicate {
			if err == nil {
				t.Fatal("accepted duplicate classes.dex")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		apk, err := zip.OpenReader(output)
		if err != nil {
			t.Fatal(err)
		}
		defer apk.Close()
		if len(apk.File) != 3 || apk.File[0].Name != "resources.arsc" || apk.File[0].Method != zip.Store ||
			apk.File[1].Name != "classes.dex" || apk.File[2].Name != "classes2.dex" {
			t.Fatalf("unexpected APK entries: %v", apk.File)
		}
		dex, err := apk.File[1].Open()
		if err != nil {
			t.Fatal(err)
		}
		defer dex.Close()
		content, err := io.ReadAll(dex)
		if err != nil || string(content) != "native DEX" {
			t.Fatalf("classes.dex = %q, %v", content, err)
		}
	}
}
