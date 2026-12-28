package stdlib

import (
	"io"
	"testing"

	"golang.org/x/sys/unix"
)

func TestUnixSupervisorMixedReadiness(t *testing.T) {
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|socketFlags, 0)
	if err != nil {
		t.Fatal(err)
	}
	env := NewEnv(io.Discard, io.Discard, nil, nil)
	defer env.CloseUnixHandles()
	defer env.CloseSockets()
	socket := env.ownSocket(pair[0])
	defer unix.Close(pair[1])

	pty := openUnixPTY(env, unixWindowSize(24, 80))
	child := unixSpawnPTY(env, []any{"/bin/sh", []string{"-c", "printf ready; read line"}, "", []string{}, false, pty}).(*unixChild)
	interests := []any{
		socketWatch(socket, unix.POLLIN),
		&socketInterest{fd: pty.fd, events: unix.POLLIN},
		&socketInterest{fd: child.exitFD, events: unix.POLLIN},
	}
	if _, err := unix.Write(pair[1], []byte("request")); err != nil {
		t.Fatal(err)
	}
	if ready := waitSockets(interests, 5000); ready[0] != 1 || ready[2] != 0 {
		t.Fatalf("socket readiness while child runs: %v", ready)
	}
	if got := readSocket(socket.openFD(), 32); string(got.data) != "request" {
		t.Fatalf("socket read: %q", got.data)
	}
	if ready := waitSockets(interests, 5000); ready[0] != 0 || ready[1] != 1 || ready[2] != 0 {
		t.Fatalf("PTY readiness while child runs: %v", ready)
	}
	if n := unixWriteNonblocking(pty.fd(), []byte("stop\n")); n != 5 {
		t.Fatalf("wrote %d bytes to PTY", n)
	}
	if result := child.wait(5000); result.kind != "exited" || result.code != 0 {
		t.Fatalf("child exit: %+v", result)
	}
	if ready := waitSockets(interests, 5000); ready[0] != 0 || ready[1] != 1 || ready[2] != 1 {
		t.Fatalf("readiness after child exit: %v", ready)
	}
}

func TestUnixAttachedCleanupReapsChild(t *testing.T) {
	env := NewEnv(io.Discard, io.Discard, nil, nil)
	child := unixSpawn(env, []any{"/bin/sh", []string{"-c", "read line"}, "", []string{}, false, "pipe", "null", "null", false}).(*unixChild)
	if result := child.wait(0); result.kind != "timeout" {
		t.Fatalf("expected a live child, got %+v", result)
	}
	env.CloseUnixHandles()
	if result := child.wait(0); result.kind != "signaled" || result.code != int64(unix.SIGKILL) {
		t.Fatalf("child was not killed and reaped: %+v", result)
	}
}
