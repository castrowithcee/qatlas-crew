//go:build linux || darwin

package proto

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
)

// Listen creates a socket at path that only this user can open.
func Listen(path string) (Listener, error) { return listenUnix(path, uint32(os.Getuid())) }

// Dial connects to a server of this user at path.
func Dial(path string) (io.ReadWriteCloser, error) { return dialUnix(path, uint32(os.Getuid())) }

type unixListener struct {
	l   *net.UnixListener
	uid uint32
}

// listenUnix accepts only peers with user id uid.
func listenUnix(path string, uid uint32) (Listener, error) {
	if err := removeStale(path); err != nil {
		return nil, err
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = l.Close()
		return nil, err
	}
	return &unixListener{l, uid}, nil
}

// removeStale deletes a socket nobody listens on. Anything else at path is an error.
func removeStale(path string) error {
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode().Type() != os.ModeSocket {
		return fmt.Errorf("proto: %s exists and is not a socket", path)
	}
	if c, err := net.Dial("unix", path); err == nil {
		_ = c.Close()
		return fmt.Errorf("proto: %s is in use", path)
	}
	return os.Remove(path)
}

func (u *unixListener) Accept() (io.ReadWriteCloser, error) {
	for {
		c, err := u.l.AcceptUnix()
		if err != nil {
			return nil, err
		}
		if uid, err := peerUID(c); err != nil || uid != u.uid {
			_ = c.Close()
			continue
		}
		return c, nil
	}
}

func (u *unixListener) Close() error { return u.l.Close() }

// dialUnix connects and checks that the server runs as user id uid.
func dialUnix(path string, uid uint32) (io.ReadWriteCloser, error) {
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if got, err := peerUID(c); err != nil || got != uid {
		_ = c.Close()
		return nil, fmt.Errorf("proto: server at %s belongs to another user", path)
	}
	return c, nil
}

func peerUID(c *net.UnixConn) (uint32, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return 0, err
	}
	var uid uint32
	var cerr error
	if err := raw.Control(func(fd uintptr) { uid, cerr = peerCred(int(fd)) }); err != nil {
		return 0, err
	}
	return uid, cerr
}
