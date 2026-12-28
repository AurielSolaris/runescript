package stdlib

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/AurielSolaris/runescript/internal/types"
	"golang.org/x/sys/unix"
)

var unixChildType = types.NewOpaque("unix.Child")

type unixExit struct {
	kind    string
	code    int64
	message string
}

type unixChild struct {
	process        *os.Process
	detached       bool
	input          *os.File
	inputFD        int
	stdout, stderr *os.File
	done           chan struct{}
	result         unixExit

	mu     sync.Mutex // protects exit publication and the optional event descriptor
	event  *os.File
	closed bool
}

func unixProcessFunctions(p *Package) {
	s, i, wide, b, v := types.StringT, types.Int, types.Int64, types.BoolT, types.VoidT
	stringsType, bytes := types.NewArray(s), types.NewArray(types.Uint8)
	result := types.NewOpaque("unix.Exit")
	p.Types["Child"], p.Types["Exit"] = unixChildType, result
	p.add(
		envFn("spawn", unixChildType, unixSpawn, s, stringsType, s, stringsType, b, s, s, s, b),
		fn("wait", result, func(a []any) any {
			return a[0].(*unixChild).wait(a[1].(int64))
		}, unixChildType, wide),
		fn("exitKind", s, func(a []any) any { return a[0].(unixExit).kind }, result),
		fn("exitCode", i, func(a []any) any { return a[0].(unixExit).code }, result),
		fn("exitMessage", s, func(a []any) any { return a[0].(unixExit).message }, result),
		fn("signal", b, func(a []any) any {
			child, signal := a[0].(*unixChild), a[1].(int64)
			child.checkOpen()
			if signal < 0 || signal > 64 {
				rangeFault("signal must be between 0 and 64")
			}
			if child.process == nil {
				return false
			}
			err := child.process.Signal(syscall.Signal(signal))
			if errors.Is(err, os.ErrProcessDone) {
				return false
			}
			unixCheck(err)
			return true
		}, unixChildType, i),
		fn("writeStdin", i, func(a []any) any {
			child := a[0].(*unixChild)
			child.checkOpen()
			if child.input == nil {
				argFault("child has no open stdin pipe")
			}
			return unixWriteNonblocking(child.inputFD, a[1].([]byte))
		}, unixChildType, bytes),
		fn("closeStdin", v, func(a []any) any {
			child := a[0].(*unixChild)
			child.checkOpen()
			if child.input != nil {
				err := child.input.Close()
				child.input = nil
				unixCheck(err)
			}
			return nil
		}, unixChildType),
		fn("readStdout", bytes, func(a []any) any {
			child := a[0].(*unixChild)
			child.checkOpen()
			return unixReadAt(child.stdout, a[1].(int64), a[2].(int64))
		}, unixChildType, wide, i),
		fn("readStderr", bytes, func(a []any) any {
			child := a[0].(*unixChild)
			child.checkOpen()
			return unixReadAt(child.stderr, a[1].(int64), a[2].(int64))
		}, unixChildType, wide, i),
		fn("exited", socketInterestType, func(a []any) any {
			child := a[0].(*unixChild)
			child.exitFD()
			return &socketInterest{fd: child.exitFD, events: unix.POLLIN}
		}, unixChildType),
		envFn("close", v, func(env *Env, a []any) any {
			unixCheck(env.closeUnixHandle(a[0].(*unixChild)))
			return nil
		}, unixChildType),
	)
}

func unixCheck(err error) {
	if err != nil {
		unixFault(err)
	}
}

func unixCommand(executable string, args []string, cwd string, overrides []string, inherit bool) (*exec.Cmd, error) {
	if executable == "" {
		argFault("expected an executable")
	}
	env := []string{}
	if inherit {
		env = os.Environ()
	}
	for _, entry := range overrides {
		name, _, ok := strings.Cut(entry, "=")
		if !ok || name == "" || strings.IndexByte(entry, 0) >= 0 {
			argFault("environment entries must be NAME=value without NUL bytes")
		}
	}
	env = append(env, overrides...)
	path := executable
	if !strings.ContainsRune(path, '/') {
		search := ""
		for _, entry := range env {
			if value, ok := strings.CutPrefix(entry, "PATH="); ok {
				search = value
			}
		}
		var err error
		path, err = unixLookPath(cwd, search, executable)
		if err != nil {
			return nil, err
		}
	}
	return &exec.Cmd{Path: path, Args: append([]string{executable}, args...), Dir: cwd, Env: env}, nil
}

func unixLookPath(cwd, search, executable string) (string, error) {
	// A relative PATH entry is relative to the child's working directory.
	if !filepath.IsAbs(cwd) {
		base, err := os.Getwd()
		if err != nil {
			return "", err
		}
		cwd = base + "/" + cwd
	}
	var denied bool
	for _, dir := range filepath.SplitList(search) {
		if dir == "" {
			dir = "."
		}
		path := dir + "/" + executable
		if !filepath.IsAbs(path) {
			path = cwd + "/" + path
		}
		info, err := os.Stat(path)
		if err == nil && info.Mode().IsRegular() {
			err = unix.Faccessat(unix.AT_FDCWD, path, unix.X_OK, unix.AT_EACCESS)
			if err == nil {
				return path, nil
			}
		}
		denied = denied || errors.Is(err, os.ErrPermission)
	}
	if denied {
		return "", &exec.Error{Name: executable, Err: os.ErrPermission}
	}
	return "", &exec.Error{Name: executable, Err: exec.ErrNotFound}
}

func unixSpawn(env *Env, a []any) any {
	stdin, stdout, stderr, detached := str(a[5]), str(a[6]), str(a[7]), a[8].(bool)
	if stdin != "null" && stdin != "inherit" && stdin != "pipe" {
		argFault("stdin must be null, inherit, or pipe")
	}
	for _, mode := range []string{stdout, stderr} {
		if mode != "null" && mode != "inherit" && mode != "capture" {
			argFault("stdout and stderr must be null, inherit, or capture")
		}
	}
	cmd, err := unixCommand(str(a[0]), a[1].([]string), str(a[2]), a[3].([]string), a[4].(bool))
	if err != nil {
		return unixFailedChild(env, err)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: detached}
	child := &unixChild{done: make(chan struct{}), detached: detached}
	started := false
	defer func() {
		if !started {
			child.Close()
		}
	}()
	switch stdin {
	case "inherit":
		if env.stdinFile == nil || env.Stdin.Buffered() != 0 {
			argFault("inherited stdin requires an unbuffered host file descriptor")
		}
		cmd.Stdin = env.stdinFile
	case "pipe":
		reader, writer, err := os.Pipe()
		if err != nil {
			return unixFailedChild(env, err)
		}
		defer reader.Close()
		child.input, cmd.Stdin = writer, reader
		child.inputFD = int(writer.Fd())
		if err := unix.SetNonblock(child.inputFD, true); err != nil {
			return unixFailedChild(env, err)
		}
	}
	child.stdout, err = unixProcessOutput(stdout, env.Stdout, &cmd.Stdout)
	if err != nil {
		return unixFailedChild(env, err)
	}
	child.stderr, err = unixProcessOutput(stderr, env.Stderr, &cmd.Stderr)
	if err != nil {
		return unixFailedChild(env, err)
	}
	if err := child.start(env, cmd); err != nil {
		return unixFailedChild(env, err)
	}
	started = true
	return child
}

func unixProcessOutput(mode string, host io.Writer, target *io.Writer) (*os.File, error) {
	switch mode {
	case "inherit":
		file, ok := host.(*os.File)
		if !ok {
			argFault("inherited output requires a host file descriptor")
		}
		*target = file
	case "capture":
		file, err := os.CreateTemp("", "runescript-output-*")
		if err != nil {
			return nil, err
		}
		if err := os.Remove(file.Name()); err != nil {
			file.Close()
			return nil, err
		}
		*target = file
		return file, nil
	}
	return nil, nil
}

func unixFailedChild(env *Env, err error) *unixChild {
	child := &unixChild{done: make(chan struct{})}
	child.finish(unixExit{kind: "launch-failed", message: err.Error()})
	env.ownUnixHandle(child)
	return child
}

func (child *unixChild) start(env *Env, cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	child.process = cmd.Process
	env.ownUnixHandle(child)
	go func() {
		err := cmd.Wait()
		state := cmd.ProcessState
		switch {
		case state != nil:
			status := state.Sys().(syscall.WaitStatus)
			if status.Signaled() {
				child.finish(unixExit{kind: "signaled", code: int64(status.Signal())})
			} else {
				child.finish(unixExit{kind: "exited", code: int64(state.ExitCode())})
			}
		default:
			child.finish(unixExit{kind: "wait-failed", message: err.Error()})
		}
	}()
	return nil
}

func (child *unixChild) checkOpen() {
	if child.closed {
		unixFault(os.ErrClosed)
	}
}

func (child *unixChild) finish(result unixExit) {
	child.mu.Lock()
	defer child.mu.Unlock()
	child.result = result
	close(child.done)
	if child.event != nil {
		unixNotifyExit(child.event)
	}
}

func (child *unixChild) wait(timeout int64) unixExit {
	if timeout < -1 || timeout > math.MaxInt32 {
		rangeFault("timeout must be -1 or between 0 and %d milliseconds", math.MaxInt32)
	}
	select {
	case <-child.done:
		return child.result
	default:
	}
	if timeout == -1 {
		<-child.done
		return child.result
	}
	if timeout > 0 {
		timer := time.NewTimer(time.Duration(timeout) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-child.done:
			return child.result
		case <-timer.C:
		}
	}
	return unixExit{kind: "timeout"}
}

func (child *unixChild) exitFD() int {
	child.checkOpen()
	child.mu.Lock()
	defer child.mu.Unlock()
	if child.event == nil {
		var initial uint
		select {
		case <-child.done:
			initial = 1
		default:
		}
		fd, err := unix.Eventfd(initial, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
		unixCheck(err)
		child.event = os.NewFile(uintptr(fd), "child exit")
	}
	return int(child.event.Fd())
}

func unixNotifyExit(event *os.File) {
	// The readiness notification stays set for subsequent waits.
	var data [8]byte
	binary.NativeEndian.PutUint64(data[:], 1)
	for {
		if _, err := unix.Write(int(event.Fd()), data[:]); err != unix.EINTR {
			return
		}
	}
}

func (child *unixChild) Close() error {
	if child.closed {
		return nil
	}
	child.closed = true
	var err error
	if child.process != nil && !child.detached {
		err = child.process.Kill()
		if errors.Is(err, os.ErrProcessDone) {
			err = nil
		}
		if err == nil {
			<-child.done
		}
	}
	child.mu.Lock()
	defer child.mu.Unlock()
	for _, file := range []*os.File{child.input, child.stdout, child.stderr, child.event} {
		if file != nil {
			err = errors.Join(err, file.Close())
		}
	}
	child.event = nil
	return err
}

func unixReadAt(file *os.File, offset, limit int64) []byte {
	if file == nil {
		argFault("stream is not captured")
	}
	if offset < 0 || limit <= 0 {
		argFault("expected a nonnegative offset and a positive byte count")
	}
	data := make([]byte, min(limit, socketChunkSize))
	n, err := file.ReadAt(data, offset)
	if err != io.EOF {
		unixCheck(err)
	}
	return data[:n]
}

func unixWriteNonblocking(fd int, data []byte) int64 {
	data = data[:min(len(data), socketChunkSize)]
	for {
		n, err := unix.Write(fd, data)
		switch err {
		case unix.EINTR:
			continue
		case unix.EAGAIN:
			return 0
		default:
			unixCheck(err)
			return int64(n)
		}
	}
}
