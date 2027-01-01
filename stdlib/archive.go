package stdlib

import (
	"bytes"

	"github.com/AurielSolaris/runescript/internal/archiveio"
	"github.com/AurielSolaris/runescript/internal/types"
)

var ArchiveEntry = types.NewOpaque("archive.Entry")

func init() {
	p := &Package{Path: "rune:archive", Qualifier: "archive", NativeOnly: true, NoJavaScript: true,
		Types: map[string]*types.Type{"Entry": ArchiveEntry}}
	data, entries := types.NewArray(types.Uint8), types.NewArray(ArchiveEntry)
	check := func(err error) {
		if err != nil {
			panic(Fault{Type: "ArgumentError", Message: err.Error()})
		}
	}
	packer := func(pack func([]archiveio.Entry) ([]byte, error)) func([]any) any {
		return func(a []any) any {
			values := a[0].([]any)
			in := make([]archiveio.Entry, len(values))
			for i, e := range values {
				in[i] = e.(archiveio.Entry)
			}
			out, err := pack(in)
			check(err)
			return out
		}
	}
	unpacker := func(unpack func([]byte) ([]archiveio.Entry, error)) func([]any) any {
		return func(a []any) any {
			in, err := unpack(a[0].([]byte))
			check(err)
			out := make([]any, len(in))
			for i, e := range in {
				out[i] = e
			}
			return out
		}
	}
	filter := func(codec func([]byte) ([]byte, error)) func([]any) any {
		return func(a []any) any { out, err := codec(a[0].([]byte)); check(err); return out }
	}
	p.add(
		fn("entry", ArchiveEntry, func(a []any) any {
			name := a[0].(string)
			check(archiveio.CheckEntry(name))
			return archiveio.Entry{Name: name, Data: a[1].([]byte)}
		}, types.StringT, data),
		fn("name", types.StringT, func(a []any) any { return a[0].(archiveio.Entry).Name }, ArchiveEntry),
		fn("bytes", data, func(a []any) any { return bytes.Clone(a[0].(archiveio.Entry).Data) }, ArchiveEntry),
		fn("zip", data, packer(archiveio.PackZIP), entries),
		fn("unzip", entries, unpacker(archiveio.UnpackZIP), data),
		fn("tar", data, packer(archiveio.PackTAR), entries),
		fn("untar", entries, unpacker(archiveio.UnpackTAR), data),
		fn("gzip", data, filter(archiveio.Gzip), data),
		fn("gunzip", data, filter(archiveio.Gunzip), data),
	)
	register(p)
}
