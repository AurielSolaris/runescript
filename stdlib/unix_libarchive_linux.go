package stdlib

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/ebitengine/purego"
)

type archiveAPI struct {
	readNew, writeNew, entryNew    func() uintptr
	readFree, writeFree, readClose func(uintptr) int32
	writeClose                     func(uintptr) int32
	entryFree                      func(uintptr)
	readFormatRaw, readFormatEmpty func(uintptr) int32
	writeFormatRaw                 func(uintptr) int32
	readBzip2, readXZ, readZstd    func(uintptr) int32
	writeAddFilter                 func(uintptr, string) int32
	writeLastBlock                 func(uintptr, int32) int32
	readOpenFD                     func(uintptr, int32, uintptr) int32
	writeOpenFD                    func(uintptr, int32) int32
	nextHeader                     func(uintptr, *uintptr) int32
	filterCount                    func(uintptr) int32
	filterName                     func(uintptr, int32) string
	errorString                    func(uintptr) string
	entryPath                      func(uintptr, string)
	entrySize                      func(uintptr, int64)
	entryType, entryPerm           func(uintptr, uint32)
	writeHeader                    func(uintptr, uintptr) int32
	readData, writeData            func(uintptr, []byte, uintptr) int
}

var loadArchiveAPI = sync.OnceValues(func() (*archiveAPI, error) {
	lib, err := purego.Dlopen("libarchive.so.13", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("libarchive.so.13 is required for bzip2, xz, and zstd: %w", err)
	}
	api := &archiveAPI{}
	symbols := map[string]any{
		"read_new": &api.readNew, "write_new": &api.writeNew,
		"read_free": &api.readFree, "write_free": &api.writeFree,
		"read_close": &api.readClose, "write_close": &api.writeClose,
		"entry_new": &api.entryNew, "entry_free": &api.entryFree,
		"read_support_format_raw": &api.readFormatRaw, "read_support_format_empty": &api.readFormatEmpty,
		"write_set_format_raw":      &api.writeFormatRaw,
		"read_support_filter_bzip2": &api.readBzip2, "read_support_filter_xz": &api.readXZ,
		"read_support_filter_zstd": &api.readZstd, "write_add_filter_by_name": &api.writeAddFilter,
		"write_set_bytes_in_last_block": &api.writeLastBlock,
		"read_open_fd":                  &api.readOpenFD, "write_open_fd": &api.writeOpenFD,
		"read_next_header": &api.nextHeader, "error_string": &api.errorString,
		"filter_count": &api.filterCount, "filter_name": &api.filterName,
		"entry_set_pathname": &api.entryPath, "entry_set_size": &api.entrySize,
		"entry_set_filetype": &api.entryType, "entry_set_perm": &api.entryPerm,
		"write_header": &api.writeHeader, "read_data": &api.readData, "write_data": &api.writeData,
	}
	for name, function := range symbols {
		pointer, err := purego.Dlsym(lib, "archive_"+name)
		if err != nil {
			purego.Dlclose(lib)
			return nil, err
		}
		purego.RegisterFunc(function, pointer)
	}
	return api, nil
})

func (api *archiveAPI) check(handle uintptr, result int32) error {
	// Warnings from filter registration can mean libarchive is falling back
	// to the installed utility. Require an in-process codec.
	if result < 0 {
		return fmt.Errorf("libarchive: %s", api.errorString(handle))
	}
	return nil
}

func libarchiveFilter(format string, input io.Reader, output io.Writer, decode bool) error {
	api, err := loadArchiveAPI()
	if err != nil {
		return err
	}
	file, staged, err := archiveReadableFile(input)
	if err != nil {
		return err
	}
	if staged {
		defer os.Remove(file.Name())
		defer file.Close()
	}
	if decode {
		return api.decode(format, file, output)
	}
	if dst, ok := output.(*os.File); ok {
		return api.encode(format, file, dst)
	}
	dst, err := os.CreateTemp("", "r-utils-output-*")
	if err != nil {
		return err
	}
	defer os.Remove(dst.Name())
	defer dst.Close()
	if err := api.encode(format, file, dst); err != nil {
		return err
	}
	if _, err := dst.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err = io.Copy(output, dst)
	return err
}

func (api *archiveAPI) encode(format string, source, destination *os.File) (err error) {
	writer := api.writeNew()
	if writer == 0 {
		return errors.New("cannot allocate archive writer")
	}
	defer api.writeFree(writer)
	if err := api.check(writer, api.writeFormatRaw(writer)); err != nil {
		return err
	}
	if err := api.check(writer, api.writeAddFilter(writer, format)); err != nil {
		return err
	}
	if err := api.check(writer, api.writeLastBlock(writer, 1)); err != nil {
		return err
	}
	if err := api.check(writer, api.writeOpenFD(writer, int32(destination.Fd()))); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, api.check(writer, api.writeClose(writer))) }()
	entry := api.entryNew()
	if entry == 0 {
		return errors.New("cannot allocate archive entry")
	}
	defer api.entryFree(entry)
	stats, err := source.Stat()
	if err != nil {
		return err
	}
	api.entryPath(entry, "data")
	api.entryType(entry, 0o100000)
	api.entryPerm(entry, 0o600)
	api.entrySize(entry, stats.Size())
	if err := api.check(writer, api.writeHeader(writer, entry)); err != nil {
		return err
	}
	buffer := make([]byte, 65536)
	for {
		n, err := source.Read(buffer)
		for remaining := buffer[:n]; len(remaining) > 0; {
			written := api.writeData(writer, remaining, uintptr(len(remaining)))
			if written < 0 {
				return api.check(writer, int32(written))
			}
			if written == 0 {
				return io.ErrShortWrite
			}
			remaining = remaining[written:]
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (api *archiveAPI) decode(format string, source *os.File, destination io.Writer) error {
	reader := api.readNew()
	if reader == 0 {
		return errors.New("cannot allocate archive reader")
	}
	defer api.readFree(reader)
	if err := api.check(reader, api.readFormatRaw(reader)); err != nil {
		return err
	}
	if err := api.check(reader, api.readFormatEmpty(reader)); err != nil {
		return err
	}
	filters := map[string]func(uintptr) int32{"bzip2": api.readBzip2, "xz": api.readXZ, "zstd": api.readZstd}
	filter, ok := filters[format]
	if !ok {
		return fmt.Errorf("unknown compression filter %q", format)
	}
	if err := api.check(reader, filter(reader)); err != nil {
		return err
	}
	if err := api.check(reader, api.readOpenFD(reader, int32(source.Fd()), 65536)); err != nil {
		return err
	}
	defer api.readClose(reader)
	var entry uintptr
	header := api.nextHeader(reader, &entry)
	if err := api.check(reader, header); err != nil {
		return err
	}
	found := false
	for i := int32(0); i < api.filterCount(reader); i++ {
		if api.filterName(reader, i) == format {
			found = true
		}
	}
	if !found {
		return fmt.Errorf("expected a %s stream", format)
	}
	if header == 1 { // ARCHIVE_EOF for a valid stream containing no bytes.
		return nil
	}
	buffer := make([]byte, 65536)
	for {
		n := api.readData(reader, buffer, uintptr(len(buffer)))
		if n < 0 {
			return api.check(reader, int32(n))
		}
		if n == 0 {
			return nil
		}
		written, err := destination.Write(buffer[:n])
		if err != nil {
			return err
		}
		if written != n {
			return io.ErrShortWrite
		}
	}
}
