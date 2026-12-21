package stdlib

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/AurielSolaris/runescript/internal/types"
)

func unixArchiveFunctions(p *Package) {
	s, b, v := types.StringT, types.BoolT, types.VoidT
	p.add(
		envFn("compress", v, func(env *Env, args []any) any {
			format, input, output := str(args[0]), str(args[1]), str(args[2])
			decode, force := args[3].(bool), args[4].(bool)
			in, err := archiveInput(env, input)
			if err != nil {
				unixFault(err)
			}
			defer in.Close()
			err = archiveOutput(env, output, force, func(dst io.Writer) error {
				if output != "-" && output != "" {
					if source, ok := in.(*os.File); ok {
						info, err := source.Stat()
						if err != nil {
							return err
						}
						if err := dst.(*os.File).Chmod(info.Mode().Perm()); err != nil {
							return err
						}
					}
				}
				if format != "gzip" {
					return libarchiveFilter(format, in, dst, decode)
				}
				if decode {
					reader, err := gzip.NewReader(in)
					if err != nil {
						return err
					}
					defer reader.Close()
					_, err = io.Copy(dst, reader)
					return err
				}
				writer := gzip.NewWriter(dst)
				_, err := io.Copy(writer, in)
				return errors.Join(err, writer.Close())
			})
			if err != nil {
				unixFault(err)
			}
			return nil
		}, s, s, s, b, b),
		envFn("writeArchive", v, func(env *Env, args []any) any {
			format, output := str(args[0]), str(args[1])
			err := archiveOutput(env, output, format == "tar", func(dst io.Writer) error {
				return packArchive(format, dst, output, args[2].([]string), args[3].(bool), args[4].(bool))
			})
			if err != nil {
				unixFault(err)
			}
			return nil
		}, s, s, types.NewArray(s), b, b),
		envFn("readArchive", v, func(env *Env, args []any) any {
			err := readArchive(env, str(args[0]), str(args[1]), str(args[2]), args[3].(bool), args[4].(bool))
			if err != nil {
				unixFault(err)
			}
			return nil
		}, s, s, s, b, b),
	)
}

func archiveInput(env *Env, name string) (io.ReadCloser, error) {
	if name == "-" {
		return io.NopCloser(env.Stdin), nil
	}
	f, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%s: expected a regular file", name)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func archiveOutput(env *Env, name string, replace bool, write func(io.Writer) error) error {
	if name == "-" {
		return write(env.Stdout)
	}
	if name == "" {
		return write(io.Discard)
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".r-utils-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = errors.Join(write(f), f.Close())
	if err != nil {
		return err
	}
	if replace {
		return os.Rename(f.Name(), name)
	}
	return os.Link(f.Name(), name)
}

func safeArchivePath(name string) (string, error) {
	clean := path.Clean(name)
	if strings.HasPrefix(name, "/") || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("unsafe archive path %q", name)
	}
	// Reject internal parent traversal too. Different extractors interpret it
	// differently when an earlier component happens to be a symbolic link.
	for part := range strings.SplitSeq(name, "/") {
		if part == ".." {
			return "", fmt.Errorf("unsafe archive path %q", name)
		}
	}
	return clean, nil
}

func packArchive(format string, dst io.Writer, output string, sources []string, recursive, compressed bool) (err error) {
	out, _ := filepath.Abs(output)
	var staging string
	if f, ok := dst.(*os.File); ok {
		staging, _ = filepath.Abs(f.Name())
	}

	var appendEntry func(string, fs.FileInfo, io.Reader) error
	switch format {
	case "tar":
		if compressed {
			gz := gzip.NewWriter(dst)
			defer func() { err = errors.Join(err, gz.Close()) }()
			dst = gz
		}
		writer := tar.NewWriter(dst)
		defer func() { err = errors.Join(err, writer.Close()) }()
		appendEntry = func(name string, info fs.FileInfo, source io.Reader) error {
			header, err := tar.FileInfoHeader(info, "")
			if err != nil {
				return err
			}
			header.Name = name
			if info.IsDir() {
				header.Name += "/"
			}
			if err = writer.WriteHeader(header); err != nil || source == nil {
				return err
			}
			_, err = io.Copy(writer, source)
			return err
		}
	case "zip":
		writer := zip.NewWriter(dst)
		defer func() { err = errors.Join(err, writer.Close()) }()
		appendEntry = func(name string, info fs.FileInfo, source io.Reader) error {
			header, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			header.Name = name
			if info.IsDir() {
				header.Name += "/"
			} else {
				header.Method = zip.Deflate
			}
			entry, err := writer.CreateHeader(header)
			if err != nil || source == nil {
				return err
			}
			_, err = io.Copy(entry, source)
			return err
		}
	default:
		return fmt.Errorf("unknown archive format %q", format)
	}

	included := make(map[string]bool)
	for _, source := range sources {
		err := filepath.WalkDir(source, func(current string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			absolute, err := filepath.Abs(current)
			if err != nil {
				return err
			}
			if absolute == staging || (output != "-" && absolute == out) {
				if current == source {
					return fmt.Errorf("%s: archive cannot contain itself", current)
				}
				return nil
			}
			name, err := safeArchivePath(strings.TrimLeft(filepath.ToSlash(filepath.Clean(current)), "/"))
			if err != nil {
				return err
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if entry.IsDir() && !recursive {
				return fmt.Errorf("%s: use -r to include directories", current)
			}
			if included[name] {
				return nil
			}
			included[name] = true
			if info.IsDir() {
				return appendEntry(name, info, nil)
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("%s: only regular files and directories can be archived", current)
			}
			file, err := os.Open(current)
			if err != nil {
				return err
			}
			defer file.Close()
			return appendEntry(name, info, file)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func readArchive(env *Env, format, file, directory string, list, compressed bool) error {
	source, err := archiveInput(env, file)
	if err != nil {
		return err
	}
	defer source.Close()
	var root *os.Root
	if !list {
		if root, err = os.OpenRoot(directory); err != nil {
			return err
		}
		defer root.Close()
	}
	switch format {
	case "tar":
		var input io.Reader = source
		if compressed {
			gz, err := gzip.NewReader(input)
			if err != nil {
				return err
			}
			defer gz.Close()
			input = gz
		}
		reader := tar.NewReader(input)
		for {
			entry, err := reader.Next()
			if err == io.EOF {
				// Consume any gzip padding and verify the checksum.
				if compressed {
					_, err = io.Copy(io.Discard, input)
					return err
				}
				return nil
			}
			if err != nil {
				return err
			}
			if list {
				if _, err := fmt.Fprintln(env.Stdout, entry.Name); err != nil {
					return err
				}
				continue
			}
			if entry.Typeflag != tar.TypeReg && entry.Typeflag != tar.TypeDir {
				return fmt.Errorf("%s: unsupported archive entry type", entry.Name)
			}
			if err := extractArchiveEntry(root, entry.Name, entry.FileInfo().Mode(), reader); err != nil {
				return err
			}
		}
	case "zip":
		file, staged, err := archiveReadableFile(source)
		if err != nil {
			return err
		}
		if staged {
			defer os.Remove(file.Name())
			defer file.Close()
		}
		info, err := file.Stat()
		if err != nil {
			return err
		}
		reader, err := zip.NewReader(file, info.Size())
		if err != nil {
			return err
		}
		for _, entry := range reader.File {
			if list {
				if _, err := fmt.Fprintln(env.Stdout, entry.Name); err != nil {
					return err
				}
				continue
			}
			if err := extractZipEntry(root, entry); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("unknown archive format %q", format)
	}
}

func extractZipEntry(root *os.Root, entry *zip.File) error {
	reader, err := entry.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	return extractArchiveEntry(root, entry.Name, entry.Mode(), reader)
}

func extractArchiveEntry(root *os.Root, name string, mode fs.FileMode, stream io.Reader) error {
	target, err := safeArchivePath(name)
	if err != nil {
		return err
	}
	if mode.IsDir() {
		// Keep traversal possible even if an archive records a read-only dir.
		return root.MkdirAll(target, mode.Perm()|0o700)
	}
	if !mode.IsRegular() {
		return fmt.Errorf("%s: unsupported archive entry type", name)
	}
	if err := root.MkdirAll(path.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := root.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(f, stream)
	err = errors.Join(err, f.Close())
	if err != nil {
		root.Remove(target)
	}
	return err
}

func archiveReadableFile(input io.Reader) (*os.File, bool, error) {
	if file, ok := input.(*os.File); ok {
		return file, false, nil
	}
	f, err := os.CreateTemp("", "r-utils-input-*")
	if err != nil {
		return nil, false, err
	}
	if _, err = io.Copy(f, input); err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		f.Close()
		os.Remove(f.Name())
		return nil, false, err
	}
	return f, true, nil
}
