package tests

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/AurielSolaris/runescript/internal/diagnostics"
	"github.com/AurielSolaris/runescript/internal/driver"
	"github.com/AurielSolaris/runescript/internal/jsbuild"
	"github.com/AurielSolaris/runescript/internal/jsgen"
)

func TestUnixSocketsInGoVM(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "rs-socket-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	probe, err := net.Listen("unix", filepath.Join(dir, "probe"))
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		t.Skipf("cannot bind a local Unix socket: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	probe.Close()

	const src = `package app;
use "std:socket";
use "std:process";

protected int main() {
    string path = process.args()[0];
    socket.Listener listener = socket.bindUnix(path);
    socket.listen(listener, 8);
    socket.Interest acceptReady = socket.readable(listener);
    Array<socket.Interest> listenerSet = [acceptReady];
    if (!socket.accept(listener).isNull || socket.wait(listenerSet, 1)[0] != 0) {
        return 1;
    }
    try {
        socket.bindUnix(path);
        return 2;
    } catch (Error error) {
    }
    socket.Connection one = socket.connectUnix(path);
    socket.Connection two = socket.connectUnix(path);
    if (socket.wait(listenerSet, 1000)[0] != 1) {
        return 3;
    }
    socket.Connection first = socket.accept(listener);
    socket.Connection second = socket.accept(listener);
    Array<socket.Interest> reads = [socket.readable(first), socket.readable(second)];
    Array<socket.Interest> writes = [socket.writable(one), socket.writable(two)];
    Array<uint8> writable = socket.wait(writes, 1000);
    if (writable[0] != 1 || writable[1] != 1 || !socket.wouldBlock(socket.read(first, 8))) {
        return 4;
    }
    Array<uint8> firstFrame = [2, 17, 19];
    Array<uint8> secondFrame = [1, 23];
    if (socket.write(one, firstFrame) != 3 || socket.write(two, secondFrame) != 2) {
        return 5;
    }
    Array<uint8> readable = socket.wait(reads, 1000);
    if (readable[0] != 1 || readable[1] != 1) {
        return 6;
    }
    Array<uint8> firstLength = socket.data(socket.read(first, 1));
    Array<uint8> firstPayload = socket.data(socket.read(first, 8));
    Array<uint8> secondWhole = socket.data(socket.read(second, 8));
    if (firstLength.length != 1 || firstLength[0] != 2 ||
        firstPayload.length != 2 || firstPayload[0] != 17 || firstPayload[1] != 19 ||
        secondWhole.length != 2 || secondWhole[0] != 1 || secondWhole[1] != 23) {
        return 7;
    }
    socket.Peer identity = socket.peer(first);
    trace(socket.pid(identity), socket.uid(identity), socket.gid(identity));
    socket.shutdownWrite(one);
    if (socket.wait(reads, 1000)[0] != 1) {
        return 8;
    }
    socket.ReadResult eof = socket.read(first, 8);
    if (socket.wouldBlock(eof) || socket.data(eof).length != 0 ||
        socket.write(first, secondFrame) != 2 || socket.data(socket.read(one, 8)).length != 2) {
        return 9;
    }
    socket.close(first);
    socket.close(first);
    try {
        socket.wait(reads, 0);
        return 10;
    } catch (Error error) {
    }
    try {
        socket.write(one, firstFrame);
        return 11;
    } catch (Error error) {
    }
    return 0;
}`

	for _, registerVM := range []bool{false, true} {
		t.Run(fmt.Sprint("register=", registerVM), func(t *testing.T) {
			path := filepath.Join(dir, t.Name()[strings.LastIndex(t.Name(), "/")+1:])
			in := driver.Memory("socket.rsc", []byte(src))
			in.Args = []string{path}
			in.RegisterVM = registerVM
			var out strings.Builder
			code, ds, err := driver.RunInput(in, &out)
			if code != 0 || len(ds) != 0 || err != nil {
				t.Fatalf("exit %d, diagnostics %v, error %v", code, ds, err)
			}
			if want := fmt.Sprintf("%d %d %d\n", os.Getpid(), os.Geteuid(), os.Getegid()); out.String() != want {
				t.Errorf("peer credentials %q, want %q", out.String(), want)
			}
			info, err := os.Lstat(path)
			if err != nil || info.Mode()&os.ModeSocket == 0 {
				t.Fatalf("program should leave socket pathname for caller cleanup: %v", err)
			}
			conn, err := net.Dial("unix", path)
			if conn != nil {
				conn.Close()
			}
			if !errors.Is(err, syscall.ECONNREFUSED) {
				t.Errorf("VM exit should close the listener: %v", err)
			}
		})
	}
}

func TestSocketJavaScriptTargetDiagnostic(t *testing.T) {
	const src = `package app;
use "std:socket";
protected int main() {
    socket.connectUnix("/tmp/fixture.sock");
    return 0;
}`
	_, ds, err := jsbuild.Build("socket.rsc", []byte(src), jsgen.Options{})
	if err != nil || len(ds) != 1 || ds[0].Code != diagnostics.TargetNoJavaScript {
		t.Fatalf("diagnostics %v, error %v", ds, err)
	}
}
