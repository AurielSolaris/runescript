package tests

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AurielSolaris/runescript/internal/driver"
	"golang.org/x/sys/unix"
)

func runUnixScript(t *testing.T, source string, args ...string) {
	t.Helper()
	for _, registers := range []bool{false, true} {
		t.Run(fmt.Sprintf("register=%t", registers), func(t *testing.T) {
			in := driver.Memory("unix.rsc", []byte(source))
			in.RegisterVM, in.Args = registers, args
			var out strings.Builder
			code, ds, err := driver.RunInput(in, &out)
			if code != 0 || len(ds) != 0 || err != nil {
				t.Fatalf("exit %d, diagnostics %v, error %v, output %q", code, ds, err, out.String())
			}
		})
	}
}

func TestRuneUnixInvokeCompatibility(t *testing.T) {
	const source = `package app;
use "rune.unix";
protected int main() {
    if (unix.invoke(["/bin/sh", "-c", "exit 7"]) != 7 ||
        unix.invoke(["/bin/sh", "-c", "kill -TERM $$"]) != 143) {
        return 1;
    }
    return 0;
}`
	runUnixScript(t, source)
}

func TestRuneUnixProcess(t *testing.T) {
	const source = `package app;
use "rune:unix";
use "std:process";
use "std:socket";

protected int main() {
    Array<string> empty = [];
    unix.Child bad = unix.spawn("/no-such-executable", empty, "", empty, false,
        "null", "null", "null", false);
    unix.Exit failed = unix.wait(bad, 0);
    Array<socket.Interest> failedSet = [unix.exited(bad)];
    if (unix.exitKind(failed) != "launch-failed" || unix.exitMessage(failed) == "" ||
        socket.wait(failedSet, 0)[0] != 1 || unix.signal(bad, 15)) {
        return 2;
    }
    unix.close(bad);

    string cwd = process.args()[0];
    unix.Child child = unix.spawn("sh",
        ["-c", "read line; if [ \"$PWD\" = \"$1\" ]; then printf %s \"$VALUE$line\"; fi; printf E >&2; exit 23", "sh", cwd],
        cwd, ["PATH=/bin", "VALUE=wrong", "VALUE=V"], false, "pipe", "capture", "capture", false);
    if (unix.exitKind(unix.wait(child, 0)) != "timeout") {
        return 3;
    }
    Array<socket.Interest> running = [unix.exited(child)];
    if (socket.wait(running, 0)[0] != 0) {
        return 4;
    }
    Array<uint8> input = [73, 10];
    if (unix.writeStdin(child, input) != 2) {
        return 5;
    }
    unix.closeStdin(child);
    if (socket.wait(running, 5000)[0] != 1) {
        return 6;
    }
    unix.Exit result = unix.wait(child, 0);
    Array<uint8> output = unix.readStdout(child, 0, 16);
    Array<uint8> errorOutput = unix.readStderr(child, 0, 16);
    if (unix.exitKind(result) != "exited" || unix.exitCode(result) != 23 ||
        unix.exitCode(unix.wait(child, 0)) != 23 || unix.signal(child, 15) ||
        output.length != 2 || output[0] != 86 || output[1] != 73 ||
        errorOutput.length != 1 || errorOutput[0] != 69) {
        return 7;
    }
    unix.close(child);

    unix.Child stopped = unix.spawn("/bin/sh", ["-c", "read line"], "", empty, false,
        "pipe", "null", "null", false);
    if (!unix.signal(stopped, 15)) {
        return 8;
    }
    unix.Exit signaled = unix.wait(stopped, 5000);
    if (unix.exitKind(signaled) != "signaled" || unix.exitCode(signaled) != 15) {
        return 9;
    }
    return 0;
}`
	runUnixScript(t, source, t.TempDir())
}

func TestRuneUnixPTY(t *testing.T) {
	stty, err := exec.LookPath("stty")
	if err != nil {
		t.Skip("stty is unavailable")
	}
	const source = `package app;
use "rune:unix";
use "std:process";
use "std:socket";

protected int main() {
    unix.PTY terminal = unix.openPTY(24, 80);
    unix.resize(terminal, 37, 42);
    Array<string> environment = [];
    unix.Child child = unix.spawn(process.args()[0], ["size"], "", environment, false, terminal);
    Array<socket.Interest> interests = [unix.readable(terminal), unix.exited(child)];
    int length = 0;
    bool eof = false;
    Array<uint8> wanted = [51, 55, 32, 52, 50, 13, 10];
    int turns = 0;
    while (!eof && turns < 32) {
        socket.wait(interests, 500);
        turns += 1;
        unix.PTYRead read = unix.readPTY(terminal, 128);
        Array<uint8> payload = unix.ptyData(read);
        int index = 0;
        while (index < payload.length) {
            if (length >= wanted.length || payload[index] != wanted[length]) {
                return 3;
            }
            length += 1;
            index += 1;
        }
        eof = unix.ptyEOF(read);
    }
    unix.Exit result = unix.wait(child, 5000);
    if (!eof || length != wanted.length || unix.exitKind(result) != "exited" || unix.exitCode(result) != 0) {
        return 4;
    }
    unix.close(terminal);
    try {
        socket.wait(interests, 0);
        return 5;
    } catch (Error error) {
    }
    return 0;
}`
	runUnixScript(t, source, stty)
}

func TestRuneUnixRoot(t *testing.T) {
	const source = `package app;
use "rune:unix";
use "std:process";

protected int main() {
    unix.Root root = unix.openRoot(process.args()[0]);
    unix.File lockOne = unix.openLock(root, "lock", 384);
    unix.File lockTwo = unix.openLock(root, "lock", 384);
    unix.lock(lockOne, true);
    if (unix.tryLock(lockTwo, false)) {
        return 1;
    }
    unix.close(lockOne);
    if (!unix.tryLock(lockTwo, true)) {
        return 2;
    }
    unix.unlock(lockTwo);
    unix.mkdir(root, "state", 448);
    unix.File file = unix.createExclusive(root, "state/temp", 384);
    try {
        unix.createExclusive(root, "state/temp", 384);
        return 3;
    } catch (Error error) {
    }
    int64 offset = 4294967297;
    Array<uint8> payload = [19];
    unix.writeAt(file, offset, payload);
    unix.sync(file);
    unix.rename(root, "state/temp", "state/current");
    unix.syncDir(root, "state");
    unix.syncDir(root, ".");
    if (unix.readAt(file, offset, 1)[0] != 19) {
        return 4;
    }
    unix.link(root, "state/current", "hard");
    unix.symlink(root, "state/current", "inside");
    unix.symlink(root, "../outside", "escape");
    unix.symlink(root, process.args()[1], "absolute");
    unix.chmodAt(root, "inside", 416, true);
    unix.chownAt(root, "inside", 4294967295, 4294967295, true);
    int64 seconds = 2200000000;
    unix.setTimesAt(root, "inside", seconds, 123, seconds + 1, 456, true);
    unix.Metadata meta = unix.statAt(root, "hard", true);
    if (unix.size(meta) != offset + 1 || unix.links(meta) != 2 || unix.mode(meta) != 33184 ||
        unix.accessSeconds(meta) != seconds || unix.accessNanos(meta) != 123 ||
        unix.modifiedSeconds(meta) != seconds + 1 || unix.modifiedNanos(meta) != 456 ||
        unix.readLink(root, "escape") != "../outside") {
        return 5;
    }
    unix.setTimesAt(root, "escape", seconds, 100, seconds, 200, false);
    if (unix.modifiedNanos(unix.statAt(root, "escape", false)) != 200) {
        return 6;
    }
    try {
        unix.openFile(root, "escape", false);
        return 7;
    } catch (Error error) {
    }
    try {
        unix.chmodAt(root, "absolute", 511, true);
        return 8;
    } catch (Error error) {
    }
    try {
        unix.rename(root, "hard", "../outside");
        return 9;
    } catch (Error error) {
    }
    unix.remove(root, "hard");
    unix.remove(root, "inside");
    unix.remove(root, "escape");
    unix.remove(root, "absolute");
    unix.remove(root, "state/current");
    unix.remove(root, "state");
    unix.close(file);
    unix.close(lockTwo);
    unix.remove(root, "lock");
    unix.close(root);
    return 0;
}`
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "outside")
	if err := os.WriteFile(outside, []byte("unchanged"), 0o600); err != nil {
		t.Fatal(err)
	}
	runUnixScript(t, source, root, outside)
	got, err := os.ReadFile(outside)
	if err != nil || string(got) != "unchanged" {
		t.Fatalf("outside file changed: %q, %v", got, err)
	}
	info, err := os.Stat(outside)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("outside mode changed: %v, %v", info, err)
	}
}

func TestRuneUnixDetached(t *testing.T) {
	const source = `package app;
use "rune:unix";
use "std:process";

protected int main() {
    Array<string> environment = [];
    Array<string> paths = process.args();
    unix.Child child = unix.spawn("/bin/sh",
        ["-c", "read line < \"$1\" && printf %s \"$line\" > \"$2\"", "sh", paths[0], paths[1]],
        "", environment, false, "null", "null", "null", true);
    if (unix.exitKind(unix.wait(child, 0)) != "timeout") {
        return 1;
    }
    return 0;
}`
	for _, registers := range []bool{false, true} {
		t.Run(fmt.Sprintf("register=%t", registers), func(t *testing.T) {
			dir := t.TempDir()
			gate, output := filepath.Join(dir, "gate"), filepath.Join(dir, "output")
			if err := unix.Mkfifo(gate, 0o600); err != nil {
				t.Fatal(err)
			}

			in := driver.Memory("detached.rsc", []byte(source))
			in.RegisterVM, in.Args = registers, []string{gate, output}
			code, ds, err := driver.RunInput(in, &strings.Builder{})
			if code != 0 || len(ds) != 0 || err != nil {
				t.Fatalf("exit %d, diagnostics %v, error %v", code, ds, err)
			}

			deadline := time.Now().Add(5 * time.Second)
			var fd int
			for {
				fd, err = unix.Open(gate, unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
				if err == nil {
					break
				}
				if err != unix.ENXIO || time.Now().After(deadline) {
					t.Fatalf("detached process did not survive VM teardown: %v", err)
				}
				time.Sleep(time.Millisecond)
			}
			_, err = unix.Write(fd, []byte("alive\n"))
			unix.Close(fd)
			if err != nil {
				t.Fatal(err)
			}
			for {
				got, err := os.ReadFile(output)
				if string(got) == "alive" && err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("detached process wrote %q: %v", got, err)
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
}
