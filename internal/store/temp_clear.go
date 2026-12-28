package store

import (
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// ErrTempInUse means that a socket in a temporary folder is served, or that
// this could not be told. The folder stays then.
var ErrTempInUse = errors.New("a socket in it is served, or that cannot be told")

// The bounds of a look through a temporary folder. Beyond them it cannot be
// told whether it is in use.
const (
	maxTempEntries = 500_000
	maxTempDepth   = 64
	maxTempSockets = 1000
	probeTimeout   = 200 * time.Millisecond
)

// clearing prepares one temporary folder for its removal. It gives the user
// back the right to remove what is in it and, on Linux and macOS, looks for
// sockets that are served. All goes through a root on that folder, and no link
// is followed.
type clearing struct {
	root    *os.Root
	path    string // of root
	files   bool   // also take the read-only attribute off files, for Windows
	entries int
	sockets int
}

// prepare clears the folder name below r, whose path is dir.
func prepare(r *os.Root, dir, name string, files bool) error {
	if err := writable(r, name); err != nil {
		return err
	}
	sub, err := r.OpenRoot(name)
	if err != nil {
		return err
	}
	defer sub.Close()
	c := clearing{root: sub, path: filepath.Join(dir, name), files: files}
	return c.folder(".", 0)
}

// writable gives the owner all rights on a folder of this user. Anything else
// stays as it is.
func writable(r *os.Root, name string) error {
	info, err := r.Lstat(name)
	if err != nil || info.Mode().Type() != fs.ModeDir || !ownedByUser(info) || info.Mode().Perm()&0o700 == 0o700 {
		return err
	}
	return r.Chmod(name, info.Mode().Perm()|0o700)
}

func (c *clearing) folder(name string, depth int) error {
	if depth > maxTempDepth {
		return ErrTempInUse
	}
	f, err := c.root.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.Join(ErrTempInUse, err)
	}
	defer f.Close()
	for {
		entries, err := f.ReadDir(1000)
		for _, e := range entries {
			if err := c.entry(path.Join(name, e.Name()), e, depth); err != nil {
				return err
			}
		}
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return errors.Join(ErrTempInUse, err)
		}
	}
}

func (c *clearing) entry(name string, e fs.DirEntry, depth int) error {
	if c.entries++; c.entries > maxTempEntries {
		return ErrTempInUse
	}
	switch {
	case e.IsDir():
		if err := writable(c.root, name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return c.folder(name, depth+1)
	case c.files && e.Type().IsRegular():
		if info, err := c.root.Lstat(name); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o200 == 0 {
			_ = c.root.Chmod(name, 0o600) // the removal tells if it helped
		}
	case e.Type()&fs.ModeSocket != 0 && runtime.GOOS != "windows":
		if c.sockets++; c.sockets > maxTempSockets || served(filepath.Join(c.path, name)) {
			return ErrTempInUse
		}
	}
	return nil
}

// served reports whether a process takes connections on the socket, or whether
// that cannot be told. Only a refused connection shows that none does.
func served(socket string) bool {
	for _, network := range []string{"unix", "unixgram", "unixpacket"} {
		conn, err := net.DialTimeout(network, socket, probeTimeout)
		if err == nil {
			_ = conn.Close()
			return true
		}
		if errors.Is(err, syscall.EPROTOTYPE) { // a socket of another kind
			continue
		}
		return !errors.Is(err, syscall.ECONNREFUSED) && !errors.Is(err, fs.ErrNotExist)
	}
	return true
}
