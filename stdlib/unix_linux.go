package stdlib

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"syscall"

	"github.com/AurielSolaris/runescript/internal/types"
)

var (
	unixInfoType  = types.NewOpaque("unix.FileInfo")
	unixDiskType  = types.NewOpaque("unix.DiskInfo")
	unixRegexType = types.NewOpaque("unix.Regex")
)

func init() {
	s, i, wide, b, v := types.StringT, types.Int, types.Int64, types.BoolT, types.VoidT
	bytes := types.NewArray(types.Uint8)
	p := &Package{Path: "rune:unix", Qualifier: "unix", NativeOnly: true, Types: map[string]*types.Type{
		"FileInfo": unixInfoType, "DiskInfo": unixDiskType, "Regex": unixRegexType,
	}}
	p.add(
		envFn("readRecord", bytes, func(env *Env, a []any) any {
			return unixRecord(env.Stdin, byte(a[0].(int64)))
		}, types.Uint8),
		fn("readRecord", bytes, func(a []any) any {
			r := a[0].(*fileReader)
			if r.file == nil {
				fsFail("read", r.path, "reader is closed")
			}
			return unixRecord(r.buffer, byte(a[1].(int64)))
		}, fileReaderType, types.Uint8),
		fn("stat", unixInfoType, func(a []any) any { return unixStat(str(a[0]), true) }, s),
		fn("lstat", unixInfoType, func(a []any) any { return unixStat(str(a[0]), false) }, s),
		fn("exists", b, func(a []any) any {
			_, err := os.Lstat(str(a[0]))
			return !errors.Is(err, os.ErrNotExist)
		}, s),
		fn("mode", i, func(a []any) any { return int64(a[0].(os.FileInfo).Sys().(*syscall.Stat_t).Mode) }, unixInfoType),
		fn("size", wide, func(a []any) any { return a[0].(os.FileInfo).Size() }, unixInfoType),
		fn("blocks", wide, func(a []any) any { return a[0].(os.FileInfo).Sys().(*syscall.Stat_t).Blocks }, unixInfoType),
		fn("links", wide, func(a []any) any { return int64(a[0].(os.FileInfo).Sys().(*syscall.Stat_t).Nlink) }, unixInfoType),
		fn("identity", s, func(a []any) any {
			st := a[0].(os.FileInfo).Sys().(*syscall.Stat_t)
			return fmt.Sprintf("%d:%d", st.Dev, st.Ino)
		}, unixInfoType),
		fn("modified", s, func(a []any) any { return a[0].(os.FileInfo).ModTime().Format("2006-01-02 15:04") }, unixInfoType),
		fn("sameFile", b, func(a []any) any { return os.SameFile(a[0].(os.FileInfo), a[1].(os.FileInfo)) }, unixInfoType, unixInfoType),
		fn("copyRegular", v, func(a []any) any {
			unixCopyRegular(str(a[0]), str(a[1]))
			return nil
		}, s, s),
		fn("readLink", s, func(a []any) any {
			target, err := os.Readlink(str(a[0]))
			if err != nil {
				fsErr("read link", str(a[0]), err)
			}
			return target
		}, s),
		fn("makeLink", v, func(a []any) any {
			if err := os.Symlink(str(a[0]), str(a[1])); err != nil {
				fsErr("create link", str(a[1]), err)
			}
			return nil
		}, s, s),
		fn("realPath", s, func(a []any) any {
			resolved, err := filepath.EvalSymlinks(str(a[0]))
			if err != nil {
				fsErr("resolve", str(a[0]), err)
			}
			resolved, err = filepath.Abs(resolved)
			if err != nil {
				fsErr("resolve", str(a[0]), err)
			}
			return resolved
		}, s),
		fn("chmod", v, func(a []any) any {
			// Use the POSIX mode layout, including set-id and sticky bits.
			if err := syscall.Chmod(str(a[0]), uint32(a[1].(int64))); err != nil {
				fsErr("change mode of", str(a[0]), err)
			}
			return nil
		}, s, i),
		fn("diskInfo", unixDiskType, func(a []any) any {
			var stats syscall.Statfs_t
			if err := syscall.Statfs(str(a[0]), &stats); err != nil {
				fsErr("measure filesystem of", str(a[0]), err)
			}
			return &stats
		}, s),
		fn("diskTotal", wide, func(a []any) any {
			st := a[0].(*syscall.Statfs_t)
			return int64(st.Blocks) * int64(st.Frsize)
		}, unixDiskType),
		fn("diskUsed", wide, func(a []any) any {
			st := a[0].(*syscall.Statfs_t)
			return int64(st.Blocks-st.Bfree) * int64(st.Frsize)
		}, unixDiskType),
		fn("diskAvailable", wide, func(a []any) any {
			st := a[0].(*syscall.Statfs_t)
			return int64(st.Bavail) * int64(st.Frsize)
		}, unixDiskType),
		fn("typeOf", s, func(a []any) any { return unixContentType(a[0].([]byte)) }, bytes),
		fn("glob", b, func(a []any) any {
			ok, err := filepath.Match(str(a[0]), str(a[1]))
			if err != nil {
				unixFault(err)
			}
			return ok
		}, s, s),
		fn("compile", unixRegexType, func(a []any) any {
			r, err := regexp.Compile(str(a[0]))
			if err != nil {
				unixFault(err)
			}
			return r
		}, s),
		fn("matches", b, func(a []any) any {
			return a[0].(*regexp.Regexp).MatchString(str(a[1]))
		}, unixRegexType, s),
		fn("substitute", s, func(a []any) any {
			r, input, replacement := a[0].(*regexp.Regexp), str(a[1]), str(a[2])
			if a[3].(bool) {
				return r.ReplaceAllString(input, replacement)
			}
			at := r.FindStringSubmatchIndex(input)
			if at == nil {
				return input
			}
			return input[:at[0]] + string(r.ExpandString(nil, replacement, input, at)) + input[at[1]:]
		}, unixRegexType, s, s, b),
		envFn("invoke", i, unixInvoke, types.NewArray(s)),
		fn("signal", v, func(a []any) any {
			if err := syscall.Kill(int(a[0].(int64)), syscall.Signal(a[1].(int64))); err != nil {
				unixFault(err)
			}
			return nil
		}, i, i),
	)
	unixArchiveFunctions(p)
	unixProcessFunctions(p)
	unixPTYFunctions(p)
	unixFileFunctions(p)
	register(p)
}

func unixFault(err error) {
	panic(Fault{Type: "Error", Message: err.Error()})
}

func unixRecord(r *bufio.Reader, separator byte) []byte {
	data, err := r.ReadBytes(separator)
	if err != nil && err != io.EOF {
		unixFault(err)
	}
	return data
}

func unixStat(path string, follow bool) os.FileInfo {
	stat := os.Lstat
	if follow {
		stat = os.Stat
	}
	info, err := stat(path)
	if err != nil {
		fsErr("stat", path, err)
	}
	return info
}

func unixCopyRegular(from, to string) {
	// Nonblocking opens avoid getting stuck if a file is replaced with a FIFO.
	src, err := os.OpenFile(from, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		fsErr("open", from, err)
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		fsErr("stat", from, err)
	}
	if !info.Mode().IsRegular() {
		fsFail("copy", from, "not a regular file")
	}
	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|syscall.O_NONBLOCK, info.Mode().Perm())
	if err != nil {
		fsErr("open", to, err)
	}
	defer dst.Close()
	target, err := dst.Stat()
	if err != nil {
		fsErr("stat", to, err)
	}
	if os.SameFile(info, target) {
		fsFail("copy", to, "source and destination are the same file")
	}
	if !target.Mode().IsRegular() {
		fsFail("copy to", to, "not a regular file")
	}
	if err = dst.Truncate(0); err == nil {
		_, err = io.Copy(dst, src)
	}
	if closeErr := dst.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		fsErr("copy to", to, err)
	}
}

func unixContentType(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x7fELF")):
		return "application/x-elf"
	case bytes.HasPrefix(data, []byte("BZh")):
		return "application/x-bzip2"
	case bytes.HasPrefix(data, []byte("\xfd7zXZ\x00")):
		return "application/x-xz"
	case bytes.HasPrefix(data, []byte("\x28\xb5\x2f\xfd")):
		return "application/zstd"
	case len(data) >= 262 && string(data[257:262]) == "ustar":
		return "application/x-tar"
	default:
		return http.DetectContentType(data)
	}
}

func unixInvoke(env *Env, a []any) any {
	args := a[0].([]string)
	if len(args) == 0 {
		panic(Fault{Type: "ArgumentError", Message: "expected an executable"})
	}
	cmd := exec.Command(args[0], args[1:]...)
	// The calling utility owns stdin, so children get /dev/null.
	cmd.Stdout, cmd.Stderr = env.Stdout, env.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return int64(0)
	case errors.As(err, &exit):
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return int64(128 + status.Signal())
		}
		return int64(exit.ExitCode())
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, os.ErrNotExist):
		fmt.Fprintln(env.Stderr, err)
		return int64(127)
	default:
		fmt.Fprintln(env.Stderr, err)
		return int64(126)
	}
}
