package stdlib

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/AurielSolaris/runescript/internal/types"
	"golang.org/x/sys/unix"
)

type unixRoot struct {
	root *os.Root
	dir  *os.File
}

type unixFile struct {
	file *os.File
}

func unixFileFunctions(p *Package) {
	s, v, b, i, wide, u32 := types.StringT, types.VoidT, types.BoolT, types.Int, types.Int64, types.Uint32
	bytes := types.NewArray(types.Uint8)
	root, file, meta := types.NewOpaque("unix.Root"), types.NewOpaque("unix.File"), types.NewOpaque("unix.Metadata")
	p.Types["Root"], p.Types["File"], p.Types["Metadata"] = root, file, meta
	p.add(
		envFn("openRoot", root, func(env *Env, a []any) any {
			path := str(a[0])
			r, err := os.OpenRoot(path)
			unixCheck(err)
			dir, err := r.Open(".")
			if err != nil {
				r.Close()
				unixFault(err)
			}
			handle := &unixRoot{root: r, dir: dir}
			env.ownUnixHandle(handle)
			return handle
		}, s),
		envFn("close", v, func(env *Env, a []any) any {
			unixCheck(env.closeUnixHandle(a[0].(*unixRoot)))
			return nil
		}, root),
		envFn("openFile", file, func(env *Env, a []any) any {
			flags := unix.O_RDONLY
			if a[2].(bool) {
				flags = unix.O_RDWR
			}
			return openUnixFile(env, a[0].(*unixRoot), str(a[1]), flags, 0)
		}, root, s, b),
		envFn("createExclusive", file, func(env *Env, a []any) any {
			return openUnixFile(env, a[0].(*unixRoot), str(a[1]), unix.O_RDWR|unix.O_CREAT|unix.O_EXCL, unixMode(a[2]))
		}, root, s, u32),
		envFn("openLock", file, func(env *Env, a []any) any {
			return openUnixFile(env, a[0].(*unixRoot), str(a[1]), unix.O_RDWR|unix.O_CREAT|unix.O_NOFOLLOW, unixMode(a[2]))
		}, root, s, u32),
		envFn("close", v, func(env *Env, a []any) any {
			unixCheck(env.closeUnixHandle(a[0].(*unixFile)))
			return nil
		}, file),
		fn("readAt", bytes, func(a []any) any {
			return unixReadAt(a[0].(*unixFile).open(), a[1].(int64), a[2].(int64))
		}, file, wide, i),
		fn("writeAt", i, func(a []any) any {
			f, offset, data := a[0].(*unixFile).open(), a[1].(int64), a[2].([]byte)
			if offset < 0 || offset > math.MaxInt64-int64(len(data)) {
				rangeFault("write range must fit a nonnegative int64 offset")
			}
			n, err := f.WriteAt(data, offset)
			unixCheck(err)
			return int64(n)
		}, file, wide, bytes),
		fn("truncate", v, func(a []any) any {
			unixCheck(a[0].(*unixFile).open().Truncate(a[1].(int64)))
			return nil
		}, file, wide),
		fn("lock", v, func(a []any) any {
			unixFlock(a[0].(*unixFile), unixLockMode(a[1].(bool)))
			return nil
		}, file, b),
		fn("tryLock", b, func(a []any) any {
			return unixFlock(a[0].(*unixFile), unixLockMode(a[1].(bool))|unix.LOCK_NB)
		}, file, b),
		fn("unlock", v, func(a []any) any {
			unixFlock(a[0].(*unixFile), unix.LOCK_UN)
			return nil
		}, file),
		fn("sync", v, func(a []any) any {
			unixCheck(a[0].(*unixFile).open().Sync())
			return nil
		}, file),
		fn("syncDir", v, func(a []any) any {
			fd := a[0].(*unixRoot).open(str(a[1]), unix.O_RDONLY|unix.O_DIRECTORY, 0)
			defer unix.Close(fd)
			unixCheck(unix.Fsync(fd))
			return nil
		}, root, s),
		fn("rename", v, func(a []any) any {
			r := a[0].(*unixRoot).root
			unixCheck(r.Rename(unixRelativePath(str(a[1])), unixRelativePath(str(a[2]))))
			return nil
		}, root, s, s),
		fn("mkdir", v, func(a []any) any {
			r := a[0].(*unixRoot).root
			mode := unixMode(a[2])
			perm := os.FileMode(mode & 0o777)
			if mode&unix.S_ISGID != 0 {
				perm |= os.ModeSetgid
			}
			if mode&unix.S_ISUID != 0 {
				perm |= os.ModeSetuid
			}
			if mode&unix.S_ISVTX != 0 {
				perm |= os.ModeSticky
			}
			unixCheck(r.Mkdir(unixRelativePath(str(a[1])), perm))
			return nil
		}, root, s, u32),
		fn("remove", v, func(a []any) any {
			unixCheck(a[0].(*unixRoot).root.Remove(unixRelativePath(str(a[1]))))
			return nil
		}, root, s),
		fn("symlink", v, func(a []any) any {
			unixCheck(a[0].(*unixRoot).root.Symlink(str(a[1]), unixRelativePath(str(a[2]))))
			return nil
		}, root, s, s),
		fn("readLink", s, func(a []any) any {
			target, err := a[0].(*unixRoot).root.Readlink(unixRelativePath(str(a[1])))
			unixCheck(err)
			return target
		}, root, s),
		fn("link", v, func(a []any) any {
			unixCheck(a[0].(*unixRoot).root.Link(unixRelativePath(str(a[1])), unixRelativePath(str(a[2]))))
			return nil
		}, root, s, s),
		fn("statAt", meta, func(a []any) any {
			fd := a[0].(*unixRoot).metadataFD(str(a[1]), a[2].(bool))
			defer unix.Close(fd)
			var value unix.Statx_t
			unixCheck(unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_BASIC_STATS, &value))
			if value.Mask&unix.STATX_BASIC_STATS != unix.STATX_BASIC_STATS {
				unixFault(unix.EOPNOTSUPP)
			}
			return value
		}, root, s, b),
		fn("mode", u32, func(a []any) any { return int64(a[0].(unix.Statx_t).Mode) }, meta),
		fn("uid", u32, func(a []any) any { return int64(a[0].(unix.Statx_t).Uid) }, meta),
		fn("gid", u32, func(a []any) any { return int64(a[0].(unix.Statx_t).Gid) }, meta),
		fn("links", u32, func(a []any) any { return int64(a[0].(unix.Statx_t).Nlink) }, meta),
		fn("size", wide, func(a []any) any { return int64(a[0].(unix.Statx_t).Size) }, meta),
		fn("accessSeconds", wide, func(a []any) any { return a[0].(unix.Statx_t).Atime.Sec }, meta),
		fn("accessNanos", u32, func(a []any) any { return int64(a[0].(unix.Statx_t).Atime.Nsec) }, meta),
		fn("modifiedSeconds", wide, func(a []any) any { return a[0].(unix.Statx_t).Mtime.Sec }, meta),
		fn("modifiedNanos", u32, func(a []any) any { return int64(a[0].(unix.Statx_t).Mtime.Nsec) }, meta),
		fn("chmodAt", v, func(a []any) any {
			fd := a[0].(*unixRoot).metadataFD(str(a[1]), a[3].(bool))
			defer unix.Close(fd)
			unixCheck(unix.Fchmodat(fd, "", unixMode(a[2]), unix.AT_EMPTY_PATH|unix.AT_SYMLINK_NOFOLLOW))
			return nil
		}, root, s, u32, b),
		fn("chownAt", v, func(a []any) any {
			fd := a[0].(*unixRoot).metadataFD(str(a[1]), a[4].(bool))
			defer unix.Close(fd)
			uid, gid := uint32(a[2].(int64)), uint32(a[3].(int64))
			unixCheck(unix.Fchownat(fd, "", int(uid), int(gid), unix.AT_EMPTY_PATH|unix.AT_SYMLINK_NOFOLLOW))
			return nil
		}, root, s, u32, u32, b),
		fn("setTimesAt", v, func(a []any) any {
			fd := a[0].(*unixRoot).metadataFD(str(a[1]), a[6].(bool))
			defer unix.Close(fd)
			times := [2][2]int64{
				{a[2].(int64), a[3].(int64)},
				{a[4].(int64), a[5].(int64)},
			}
			for _, stamp := range times {
				if stamp[1] < 0 || stamp[1] >= 1_000_000_000 {
					rangeFault("nanoseconds must be between 0 and 999999999")
				}
			}
			unixCheck(unixSetTimes(fd, &times))
			return nil
		}, root, s, wide, u32, wide, u32, b),
	)
}

func unixMode(value any) uint32 {
	mode := uint32(value.(int64))
	if mode > 0o7777 {
		rangeFault("mode must contain only POSIX permission and special bits")
	}
	return mode
}

func unixRelativePath(path string) string {
	if path == "" || filepath.IsAbs(path) || strings.IndexByte(path, 0) >= 0 {
		argFault("expected a nonempty relative path without NUL bytes")
	}
	return path
}

func (r *unixRoot) open(path string, flags int, mode uint32) int {
	path = unixRelativePath(path)
	if r.dir == nil {
		unixFault(os.ErrClosed)
	}
	how := unix.OpenHow{
		Flags:   uint64(flags | unix.O_CLOEXEC),
		Mode:    uint64(mode),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS,
	}
	for {
		fd, err := unix.Openat2(int(r.dir.Fd()), path, &how)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			unixFault(&os.PathError{Op: "open beneath root", Path: path, Err: err})
		}
		return fd
	}
}

func (r *unixRoot) metadataFD(path string, follow bool) int {
	flags := unix.O_PATH
	if !follow {
		flags |= unix.O_NOFOLLOW
	}
	return r.open(path, flags, 0)
}

func (r *unixRoot) Close() error {
	if r.dir == nil {
		return nil
	}
	err := errors.Join(r.root.Close(), r.dir.Close())
	r.dir = nil
	return err
}

func openUnixFile(env *Env, root *unixRoot, path string, flags int, mode uint32) *unixFile {
	fd := root.open(path, flags|unix.O_NONBLOCK|unix.O_NOCTTY, mode)
	var info unix.Stat_t
	err := unix.Fstat(fd, &info)
	if err == nil && info.Mode&unix.S_IFMT != unix.S_IFREG {
		err = unix.EINVAL
	}
	if err != nil {
		unix.Close(fd)
		unixFault(&os.PathError{Op: "open regular file", Path: path, Err: err})
	}
	f := &unixFile{file: os.NewFile(uintptr(fd), path)}
	env.ownUnixHandle(f)
	return f
}

func (f *unixFile) open() *os.File {
	if f.file == nil {
		unixFault(os.ErrClosed)
	}
	return f.file
}

func (f *unixFile) Close() error {
	if f.file == nil {
		return nil
	}
	err := f.file.Close()
	f.file = nil
	return err
}

func unixLockMode(exclusive bool) int {
	if exclusive {
		return unix.LOCK_EX
	}
	return unix.LOCK_SH
}

func unixFlock(file *unixFile, mode int) bool {
	fd := int(file.open().Fd())
	for {
		err := unix.Flock(fd, mode)
		switch err {
		case unix.EINTR:
			continue
		case unix.EWOULDBLOCK:
			return false
		default:
			unixCheck(err)
			return true
		}
	}
}

func unixSetTimes(fd int, times *[2][2]int64) error {
	// The time64 ABI uses signed 64-bit seconds and nanoseconds on both
	// 32-bit and 64-bit Linux. An empty path selects the pinned inode.
	var name [1]byte
	_, _, errno := unix.Syscall6(unixUtimensat, uintptr(fd), uintptr(unsafe.Pointer(&name[0])),
		uintptr(unsafe.Pointer(times)), unix.AT_EMPTY_PATH|unix.AT_SYMLINK_NOFOLLOW, 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}
