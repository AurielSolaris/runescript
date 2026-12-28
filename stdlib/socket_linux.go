package stdlib

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/AurielSolaris/runescript/internal/types"
	"golang.org/x/sys/unix"
)

const socketChunkSize = 64 * 1024
const socketFlags = unix.SOCK_NONBLOCK | unix.SOCK_CLOEXEC

var socketInterestType = types.NewOpaque("socket.Interest")

func init() {
	const path = "socket"
	s, i, b, v := types.StringT, types.Int, types.BoolT, types.VoidT
	data := types.NewArray(types.Uint8)
	listener := types.NewOpaque("socket.Listener")
	conn := types.NewOpaque("socket.Connection")
	interest := socketInterestType
	readResult := types.NewOpaque("socket.ReadResult")
	peer := types.NewOpaque("socket.Peer")
	p := &Package{Path: path, Qualifier: path, NoJavaScript: true, Types: map[string]*types.Type{
		"Listener": listener, "Connection": conn, "Interest": interest, "ReadResult": readResult, "Peer": peer,
	}}
	p.add(
		envFn("bindUnix", listener, func(env *Env, a []any) any {
			return bindSocket(env, socketAddress(str(a[0])))
		}, s),
		fn("listen", v, func(a []any) any {
			fd, backlog := a[0].(*socketDescriptor).openFD(), a[1].(int64)
			if backlog <= 0 || backlog > math.MaxInt32 {
				rangeFault("backlog must be between 1 and %d", math.MaxInt32)
			}
			socketCheck("listen", unix.Listen(fd, int(backlog)))
			return nil
		}, listener, i),
		envFn("accept", conn, func(env *Env, a []any) any {
			return acceptSocket(env, a[0].(*socketDescriptor).openFD())
		}, listener),
		envFn("connectUnix", conn, func(env *Env, a []any) any {
			return connectSocket(env, socketAddress(str(a[0])))
		}, s),
		fn("readable", interest, func(a []any) any {
			return socketWatch(a[0].(*socketDescriptor), unix.POLLIN)
		}, listener),
		fn("readable", interest, func(a []any) any {
			return socketWatch(a[0].(*socketDescriptor), unix.POLLIN)
		}, conn),
		fn("writable", interest, func(a []any) any {
			return socketWatch(a[0].(*socketDescriptor), unix.POLLOUT)
		}, conn),
		fn("wait", data, func(a []any) any {
			return waitSockets(a[0].([]any), a[1].(int64))
		}, types.NewArray(interest), types.Int64),
		fn("read", readResult, func(a []any) any {
			return readSocket(a[0].(*socketDescriptor).openFD(), a[1].(int64))
		}, conn, i),
		fn("data", data, func(a []any) any { return a[0].(*socketReadResult).data }, readResult),
		fn("wouldBlock", b, func(a []any) any { return a[0].(*socketReadResult).wouldBlock }, readResult),
		fn("write", i, func(a []any) any {
			return writeSocket(a[0].(*socketDescriptor).openFD(), a[1].([]byte))
		}, conn, data),
		fn("shutdownWrite", v, func(a []any) any {
			socketCheck("shutdown", unix.Shutdown(a[0].(*socketDescriptor).openFD(), unix.SHUT_WR))
			return nil
		}, conn),
		fn("peer", peer, func(a []any) any {
			cred, err := unix.GetsockoptUcred(a[0].(*socketDescriptor).openFD(), unix.SOL_SOCKET, unix.SO_PEERCRED)
			socketCheck("get peer credentials", err)
			return &socketPeer{pid: cred.Pid, uid: cred.Uid, gid: cred.Gid}
		}, conn),
		fn("pid", types.Int32, func(a []any) any { return int64(a[0].(*socketPeer).pid) }, peer),
		fn("uid", types.Uint32, func(a []any) any { return int64(a[0].(*socketPeer).uid) }, peer),
		fn("gid", types.Uint32, func(a []any) any { return int64(a[0].(*socketPeer).gid) }, peer),
		envFn("close", v, closeSocket, listener),
		envFn("close", v, closeSocket, conn),
	)
	p.Overloads["readable"][1].JSName = "readableConnection"
	p.Overloads["close"][1].JSName = "closeConnection"
	register(p)
}

func socketAddress(path string) *unix.SockaddrUnix {
	if path == "" || path[0] == '@' || strings.IndexByte(path, 0) >= 0 {
		argFault("expected a nonempty filesystem socket pathname without NUL bytes or a leading '@'")
	}
	if len(path) >= len(unix.RawSockaddrUnix{}.Path) {
		rangeFault("Unix socket pathname is too long")
	}
	return &unix.SockaddrUnix{Name: path}
}

func socketCheck(op string, err error) {
	if err != nil {
		panic(Fault{Type: "Error", Message: fmt.Sprintf("%s: %v", op, err)})
	}
}

func (env *Env) ownSocket(fd int) *socketDescriptor {
	descriptor := &socketDescriptor{fd: fd}
	if env.sockets == nil {
		env.sockets = make(map[*socketDescriptor]struct{})
	}
	env.sockets[descriptor] = struct{}{}
	return descriptor
}

func (descriptor *socketDescriptor) openFD() int {
	if descriptor.closed {
		panic(Fault{Type: "Error", Message: "socket is closed"})
	}
	return descriptor.fd
}

func closeSocket(env *Env, a []any) any {
	socketCheck("close", a[0].(*socketDescriptor).close(env))
	return nil
}

func (descriptor *socketDescriptor) close(env *Env) error {
	if descriptor.closed {
		return nil
	}
	descriptor.closed = true
	delete(env.sockets, descriptor)
	return unix.Close(descriptor.fd)
}

// CloseSockets releases open descriptors when the program exits.
func (env *Env) CloseSockets() {
	for descriptor := range env.sockets {
		descriptor.close(env)
	}
}

func bindSocket(env *Env, addr *unix.SockaddrUnix) *socketDescriptor {
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|socketFlags, 0)
	socketCheck("create", err)
	if err := unix.Bind(fd, addr); err != nil {
		unix.Close(fd)
		socketCheck("bind", err)
	}
	return env.ownSocket(fd)
}

func connectSocket(env *Env, addr *unix.SockaddrUnix) any {
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|socketFlags, 0)
	socketCheck("create", err)
	if err := unix.Connect(fd, addr); err != nil {
		unix.Close(fd)
		if err == unix.EAGAIN || err == unix.EINPROGRESS || err == unix.EINTR {
			return nil
		}
		socketCheck("connect", err)
	}
	return env.ownSocket(fd)
}

func acceptSocket(env *Env, listener int) any {
	for {
		fd, _, err := unix.Accept4(listener, socketFlags)
		switch err {
		case nil:
			return env.ownSocket(fd)
		case unix.EINTR:
			continue
		case unix.EAGAIN:
			return nil
		default:
			socketCheck("accept", err)
		}
	}
}

func socketWatch(descriptor *socketDescriptor, events int16) *socketInterest {
	descriptor.openFD()
	return &socketInterest{fd: descriptor.openFD, events: events}
}

func waitSockets(interests []any, timeoutMs int64) []byte {
	if timeoutMs < 0 || timeoutMs > math.MaxInt32 {
		rangeFault("timeout must be between 0 and %d milliseconds", math.MaxInt32)
	}
	pollFDs := make([]unix.PollFd, len(interests))
	for i, value := range interests {
		interest := value.(*socketInterest)
		pollFDs[i] = unix.PollFd{Fd: int32(interest.fd()), Events: interest.events}
	}
	ready := make([]byte, len(pollFDs))
	deadline := time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)
	for {
		_, err := unix.Poll(pollFDs, int(timeoutMs))
		if err != unix.EINTR {
			socketCheck("wait", err)
			break
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return ready
		}
		timeoutMs = int64((remaining + time.Millisecond - 1) / time.Millisecond)
	}
	for i, fd := range pollFDs {
		if fd.Revents != 0 {
			ready[i] = 1
		}
	}
	return ready
}

func readSocket(fd int, maxBytes int64) *socketReadResult {
	if maxBytes <= 0 {
		argFault("byte count must be positive")
	}
	data := make([]byte, min(maxBytes, socketChunkSize))
	for {
		n, err := unix.Read(fd, data)
		switch err {
		case nil:
			return &socketReadResult{data: data[:n]}
		case unix.EINTR:
			continue
		case unix.EAGAIN:
			return &socketReadResult{wouldBlock: true}
		default:
			socketCheck("read", err)
		}
	}
}

func writeSocket(fd int, data []byte) int64 {
	data = data[:min(len(data), socketChunkSize)]
	for {
		n, err := unix.SendmsgN(fd, data, nil, nil, unix.MSG_NOSIGNAL)
		switch err {
		case nil:
			return int64(n)
		case unix.EINTR:
			continue
		case unix.EAGAIN:
			return 0
		default:
			socketCheck("write", err)
		}
	}
}
