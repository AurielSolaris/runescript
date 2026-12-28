# Processes and filesystem handles with `rune:unix`

Use `use "rune:unix";` and qualify calls with `unix`. The deprecated
`rune.unix` spelling remains a compatibility alias. These APIs run on the
Linux Go VM. Use `std:socket` for Unix socket I/O and peer credentials, and
`std:http` for HTTP transport.

## Launch and supervise processes

`unix.invoke(["crun", "run", "--bundle", bundle, id])` runs a local OCI
bundle synchronously with `crun` installed. It returns the command's exit
status and routes output to the program's streams.

```rsc
package app;
use "rune:unix";

protected int main() {
    unix.Child child = unix.spawn("/bin/sh", ["-c", "printf ready"], "",
        ["PATH=/usr/bin:/bin"], false, "null", "capture", "null", false);
    unix.Exit result = unix.wait(child, 1000);
    if (unix.exitKind(result) != "exited") {
        unix.close(child);
        return 1;
    }
    Array<uint8> output = unix.readStdout(child, 0, 64);
    unix.close(child);
    if (output.length != 5) {
        return 1;
    }
    return unix.exitCode(result);
}
```

The arguments to `spawn` are the executable, arguments following `argv[0]`,
working directory, `NAME=value` overrides, whether to inherit the environment,
stdin mode, stdout mode, stderr mode, and whether to detach. An empty working
directory uses the caller's directory. An executable with a slash is a path
relative to the child directory or an absolute path. A bare executable uses
the effective child `PATH`. The last override for a variable wins.

| Stream | Modes |
| --- | --- |
| stdin | `"null"` gives EOF. `"inherit"` passes the underlying host descriptor when no input is buffered. `"pipe"` accepts bytes from `writeStdin(child, bytes)`. Close the pipe with `closeStdin(child)` to send EOF. |
| stdout and stderr | `"null"` discards output. `"inherit"` passes the host file descriptor. `"capture"` stores bytes in an unlinked temporary file. Read it with `readStdout(child, int64 offset, int maxBytes)` or `readStderr`. |

Pipe writes can be partial and return zero when they would block. Capture reads
return up to 64 KiB per call and an empty array at the current end. Bytes remain
available until the child handle is closed. Capture uses temporary disk space
proportional to the amount of output.

`unix.wait(child, timeoutMs)` accepts `0` for a poll, `-1` for an indefinite
wait, and positive milliseconds up to 2,147,483,647. A timeout leaves the child
running. Wait caches the final result, including failures.

| `exitKind(result)` | Other result data |
| --- | --- |
| `"launch-failed"` | `exitMessage` describes the launch error. Invalid option values throw an argument or range error. |
| `"exited"` | `exitCode` is the normal exit status. |
| `"signaled"` | `exitCode` is the terminating signal number. |
| `"timeout"` | The wait deadline elapsed. |
| `"wait-failed"` | `exitMessage` describes a failure collecting the host exit status. |

`unix.signal(child, number)` targets the child and returns false if the process
already ended or failed to start. This supports sending TERM, waiting with a
deadline, then sending KILL if necessary. The VM reaps each child in the
background. Closing an attached child handle, or ending the RuneScript program
with it open, kills and reaps a still-running child. This cleanup targets the
direct child. Detaching starts a new session and lets the child outlive the
program. Closing its handle releases the VM's descriptors, including the
write end of any stdin pipe, while the child keeps the descriptors it inherited.

## Interactive terminals and readiness

Allocate a terminal with `unix.openPTY(rows, columns)`. Pass it to the
six-argument overload
`unix.spawn(executable, argv, cwd, environment, inheritEnvironment, terminal)`.
All three child streams use the slave as a controlling terminal. The VM closes
its slave descriptor after a successful spawn. A failed launch leaves the
terminal available for a retry. Each terminal supports one successful attachment.

Use `unix.resize(terminal, rows, columns)` to resize it. The caller owns the
master. Use `unix.writePTY(terminal, bytes)` for input and retry any unwritten
suffix. Read with `unix.readPTY(terminal, maxBytes)` and extract bytes with
`unix.ptyData(result)`. An empty read with `unix.ptyEOF(result)` false means
the read would block. Close the master with `unix.close(terminal)`. The VM
closes any terminal handles left open at program exit.

```rsc
Array<socket.Interest> interests = [
    socket.readable(listener), unix.readable(terminal), unix.exited(child)
];
Array<uint8> ready = socket.wait(interests, 1000);
```

Import `std:socket` for the shared interest type and wait call. Result bytes
correspond to the supplied indexes. Read a ready PTY until it would block or
reaches EOF. A PTY hangup is readable, so consume remaining output and remove
the interest after EOF. A child interest stays ready once its final outcome is
available. Read it with `unix.wait(child, 0)` and remove the interest from
future waits. Drop interests before closing their handles.

## Durable updates beneath an open root

`unix.openRoot(path)` pins a directory and returns a `unix.Root`. Pass paths
relative to it. Path resolution rejects escapes. An absolute symlink target
can be stored and inspected with `readLink`, while following that link through
the root fails. A root constrains path resolution. Manage mounts, special files,
and access to the underlying directory separately.

To replace state atomically, coordinate through a stable lock file, create a
temporary file in the destination directory with `createExclusive`, write it,
call `sync`, rename it, and call `syncDir` on the directory. Sync both directories
if a rename moves an entry between them. Closing a lock handle releases the lock.

| Operation | Signature |
| --- | --- |
| Open a regular file | `openFile(root, path, bool writable) -> unix.File` |
| Create a new file | `createExclusive(root, path, uint32 mode) -> unix.File` |
| Open a stable lock file | `openLock(root, path, uint32 mode) -> unix.File` |
| Lock, poll, or unlock | `lock(file, bool exclusive)`, `tryLock(file, bool exclusive) -> bool`, `unlock(file)` |
| Read, write, or truncate | `readAt(file, int64 offset, int maxBytes) -> Array<uint8>`, `writeAt(file, int64 offset, bytes) -> int`, `truncate(file, int64 size)` |
| Flush data and directories | `sync(file)`, `syncDir(root, path)` |
| Rename or remove an entry | `rename(root, oldPath, newPath)`, `remove(root, path)` |
| Create a directory | `mkdir(root, path, uint32 mode)` |
| Create or read links | `link(root, oldPath, newPath)`, `symlink(root, target, newPath)`, `readLink(root, path) -> string` |

File reads return up to 64 KiB and an empty array at EOF. Close file and root
handles with `unix.close`. Files opened under a root have independent
lifetimes. Rooted opens use Linux `openat2` (Linux 5.6 or later).

`statAt(root, path, bool follow)` returns `unix.Metadata`. Read `mode`,
`uid`, `gid`, and `links` as `uint32`, and `size` as `int64`. Use
`accessSeconds` and `modifiedSeconds` for signed 64-bit Unix seconds, and
`accessNanos` and `modifiedNanos` for the nanosecond fractions.

- `chmodAt(root, path, uint32 mode, bool follow)` applies POSIX permission and
  special bits. It uses `fchmodat2` with descriptor addressing (Linux 6.6 or later).
- `chownAt(root, path, uint32 uid, uint32 gid, bool follow)` uses
  `4294967295` for an unchanged ID.
- `setTimesAt(root, path, int64 accessSeconds, uint32 accessNanos, int64 modifiedSeconds, uint32 modifiedNanos, bool follow)`
  sets access and modification time. Nanosecond fractions range from 0 to
  999,999,999. Passing false for `follow` addresses the symlink itself.
  Descriptor addressing for timestamps requires Linux 5.8 or later.

Linux references for [statx timestamps](https://man7.org/linux/man-pages/man2/statx.2.html),
[descriptor-based modes](https://man7.org/linux/man-pages/man2/fchmod.2.html),
and [descriptor-based timestamps](https://man7.org/linux/man-pages/man2/utimensat.2.html).
See the Go documentation for [rooted path semantics](https://pkg.go.dev/os#Root).
