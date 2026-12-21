package proto

import "io"

// Listener accepts local connections of the same user only. Accept skips
// peers of another user and returns an error only when the listener is
// closed or broken.
//
// The local channel is a Unix socket on Linux and macOS and a named pipe on
// Windows. The address passed to Listen and Dial is the socket path on Unix
// and the pipe name (without the \\.\pipe\ prefix) on Windows. The owner is
// checked from the operating system's record of the peer (peer credentials
// on Unix, the process token of the pipe client on Windows), not from file
// permissions alone.
type Listener interface {
	Accept() (io.ReadWriteCloser, error)
	Close() error
}
