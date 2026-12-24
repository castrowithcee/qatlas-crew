package vt

import (
	"io"
	"os"
	"strings"
	"syscall"
)

const shmDir = "/dev/shm/"

// readShm reads a POSIX shared memory object and removes it, as the Kitty
// protocol requires. On Linux it is a file in shmDir, which is what shm_open
// opens too.
func readShm(name string, off, size int64) ([]byte, error) {
	name = strings.TrimLeft(name, "/")
	if name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
		return nil, errSource
	}
	f, err := os.OpenFile(shmDir+name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errSource
	}
	n, err := readLength(info.Size(), off, size)
	if err != nil {
		return nil, err
	}
	// Read, not mapped: a program that shrinks the object cannot crash us.
	data := make([]byte, n)
	if _, err := io.ReadFull(io.NewSectionReader(f, off, n), data); err != nil {
		return nil, err
	}
	if now, err := os.Lstat(shmDir + name); err == nil && os.SameFile(now, info) {
		_ = os.Remove(shmDir + name)
	}
	return data, nil
}
