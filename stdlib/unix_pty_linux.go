package stdlib

import (
	"errors"
	"math"
	"os"
	"syscall"

	"github.com/AurielSolaris/runescript/internal/types"
	"golang.org/x/sys/unix"
)

type unixPTY struct {
	master int
	slave  *os.File
}

type unixPTYRead struct {
	data []byte
	eof  bool
}

func unixPTYFunctions(p *Package) {
	s, i, b, v := types.StringT, types.Int, types.BoolT, types.VoidT
	args, bytes := types.NewArray(s), types.NewArray(types.Uint8)
	pty, result := types.NewOpaque("unix.PTY"), types.NewOpaque("unix.PTYRead")
	p.Types["PTY"], p.Types["PTYRead"] = pty, result
	p.add(
		envFn("openPTY", pty, func(env *Env, a []any) any {
			return openUnixPTY(env, unixWindowSize(a[0].(int64), a[1].(int64)))
		}, i, i),
		envFn("spawn", unixChildType, unixSpawnPTY, s, args, s, args, b, pty),
		fn("resize", v, func(a []any) any {
			fd := a[0].(*unixPTY).fd()
			unixCheck(unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, unixWindowSize(a[1].(int64), a[2].(int64))))
			return nil
		}, pty, i, i),
		fn("readPTY", result, func(a []any) any {
			pty := a[0].(*unixPTY)
			fd := pty.fd()
			if pty.slave != nil {
				argFault("terminal has no child")
			}
			maxBytes := a[1].(int64)
			if maxBytes <= 0 {
				argFault("byte count must be positive")
			}
			data := make([]byte, min(maxBytes, socketChunkSize))
			for {
				n, err := unix.Read(fd, data)
				switch err {
				case nil:
					return unixPTYRead{data: data[:n], eof: n == 0}
				case unix.EINTR:
					continue
				case unix.EAGAIN:
					return unixPTYRead{}
				case unix.EIO:
					// Linux reports EIO on the master after the last slave closes.
					return unixPTYRead{eof: true}
				default:
					unixCheck(err)
				}
			}
		}, pty, i),
		fn("ptyData", bytes, func(a []any) any { return a[0].(unixPTYRead).data }, result),
		fn("ptyEOF", b, func(a []any) any { return a[0].(unixPTYRead).eof }, result),
		fn("writePTY", i, func(a []any) any {
			return unixWriteNonblocking(a[0].(*unixPTY).fd(), a[1].([]byte))
		}, pty, bytes),
		fn("readable", socketInterestType, func(a []any) any {
			pty := a[0].(*unixPTY)
			pty.fd()
			return &socketInterest{fd: pty.fd, events: unix.POLLIN}
		}, pty),
		envFn("close", v, func(env *Env, a []any) any {
			unixCheck(env.closeUnixHandle(a[0].(*unixPTY)))
			return nil
		}, pty),
	)
}

func unixWindowSize(rows, columns int64) *unix.Winsize {
	if rows <= 0 || rows > math.MaxUint16 || columns <= 0 || columns > math.MaxUint16 {
		rangeFault("terminal dimensions must be between 1 and %d", math.MaxUint16)
	}
	return &unix.Winsize{Row: uint16(rows), Col: uint16(columns)}
}

func openUnixPTY(env *Env, size *unix.Winsize) *unixPTY {
	master, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	unixCheck(err)
	pty := &unixPTY{master: master}
	owned := false
	defer func() {
		if !owned {
			pty.Close()
		}
	}()
	unixCheck(unix.IoctlSetPointerInt(master, unix.TIOCSPTLCK, 0))
	fd, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(master), unix.TIOCGPTPEER, unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOCTTY)
	if errno != 0 {
		unixFault(errno)
	}
	pty.slave = os.NewFile(fd, "PTY slave")
	unixCheck(unix.IoctlSetWinsize(master, unix.TIOCSWINSZ, size))
	env.ownUnixHandle(pty)
	owned = true
	return pty
}

func unixSpawnPTY(env *Env, a []any) any {
	pty := a[5].(*unixPTY)
	pty.fd()
	if pty.slave == nil {
		argFault("terminal is already attached")
	}
	cmd, err := unixCommand(str(a[0]), a[1].([]string), str(a[2]), a[3].([]string), a[4].(bool))
	if err != nil {
		return unixFailedChild(env, err)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = pty.slave, pty.slave, pty.slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	child := &unixChild{done: make(chan struct{})}
	if err := child.start(env, cmd); err != nil {
		return unixFailedChild(env, err)
	}
	pty.slave.Close()
	pty.slave = nil
	return child
}

func (pty *unixPTY) fd() int {
	if pty.master < 0 {
		unixFault(os.ErrClosed)
	}
	return pty.master
}

func (pty *unixPTY) Close() error {
	if pty.master < 0 {
		return nil
	}
	err := unix.Close(pty.master)
	pty.master = -1
	if pty.slave != nil {
		err = errors.Join(err, pty.slave.Close())
		pty.slave = nil
	}
	return err
}
