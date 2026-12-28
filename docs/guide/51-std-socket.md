# Unix stream sockets with `std:socket`

`std:socket` provides pathname Unix stream sockets on the Linux Go VM.
The same `socket.wait` call can also watch child exits and terminal output
from [`rune:unix`](52-rune-unix.md#interactive-terminals-and-readiness).
Connections carry bytes, so define message framing in your program and
retain any partial message across reads.

```actionscript linux-vm
package app;

use "std:socket";
use "std:process";

protected int main() {
    Array<string> arguments = process.args();
    if (arguments.length != 1) {
        trace("Usage: runescript run example.rsc SOCKET_PATH");
        return 0;
    }
    socket.Listener listener = socket.bindUnix(arguments[0]);
    try {
        socket.listen(listener, 16);
        socket.Connection client = socket.connectUnix(arguments[0]);
        if (client.isNull) {
            return 1;
        }
        try {
            Array<socket.Interest> listening = [socket.readable(listener)];
            if (socket.wait(listening, 1000)[0] == 0) {
                return 2;
            }
            socket.Connection server = socket.accept(listener);
            if (!server.isNull) {
                try {
                    socket.Peer peer = socket.peer(server);
                    trace(socket.pid(peer), socket.uid(peer), socket.gid(peer));
                } finally {
                    socket.close(server);
                }
            }
        } finally {
            socket.close(client);
        }
    } finally {
        socket.close(listener);
    }
    return 0;
}
```

Run the example with a fresh socket pathname in a directory you control.
Closing a listener leaves the pathname in place. The application owns
filesystem permissions and pathname cleanup. Binding to an existing path
fails without replacing it.

| Call | Result |
|---|---|
| `socket.bindUnix(path)` | Binds a new `socket.Listener` to a filesystem pathname. |
| `socket.listen(listener, backlog)` | Starts listening for connections. |
| `socket.accept(listener)` | Returns a `socket.Connection` or a typed null if no connection is ready. |
| `socket.connectUnix(path)` | Returns a connected handle or a typed null if the attempt could not complete immediately. Retry a null result with a bounded delay. |
| `socket.readable(listenerOrConnection)`, `socket.writable(connection)` | Create interests for `socket.wait`. |
| `socket.wait(interests, timeoutMs)` | Returns an `Array<uint8>` with one flag per interest. A one means ready, hangup, or an error to check with the next I/O call. A timeout returns all zeroes. Pass zero for an immediate check. |
| `socket.read(connection, maxBytes)` | Makes one nonblocking read of at most `maxBytes`, capped at 64 KiB, and returns a `socket.ReadResult`. |
| `socket.data(result)`, `socket.wouldBlock(result)` | Get the received bytes and whether the receive queue was empty. Empty data with `wouldBlock` false is EOF. |
| `socket.write(connection, bytes)` | Sends up to 64 KiB and returns the byte count. For nonempty input, a count of zero means retry when writable. Resume a short write at the returned offset. |
| `socket.shutdownWrite(connection)` | Sends EOF after queued bytes while leaving the read side open. |
| `socket.peer(connection)` | Returns a `socket.Peer` with `socket.pid` as `int32` and `socket.uid` and `socket.gid` as `uint32`. |
| `socket.close(listenerOrConnection)` | Releases a handle. Repeated closes are safe. Outstanding handles close at VM exit. |

Use a finite readiness timeout to return control to your event loop for
cancellation or other work. I/O errors throw catchable errors. Peer
credentials come from Linux and describe the peer at connection setup.
Your application decides which peers to authorize.
