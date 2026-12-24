package vt

/*
#include <fcntl.h>
#include <stdlib.h>
#include <sys/mman.h>

// shm_open is variadic, which cgo cannot call.
static int qc_shm_open(const char *name, int flags) { return shm_open(name, flags, 0600); }
*/
import "C"

import (
	"os"
	"runtime/debug"
	"syscall"
	"unsafe"
)

func shmOpen(name string, flags int) (*os.File, error) {
	c := C.CString(name)
	defer C.free(unsafe.Pointer(c))
	fd, err := C.qc_shm_open(c, C.int(flags))
	if fd < 0 {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

func shmUnlink(name string) {
	c := C.CString(name)
	defer C.free(unsafe.Pointer(c))
	C.shm_unlink(c)
}

// readShm reads a POSIX shared memory object and removes it, as the Kitty
// protocol requires. macOS can only map it.
func readShm(name string, off, size int64) ([]byte, error) {
	f, err := shmOpen(name, os.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	n, err := readLength(info.Size(), off, size)
	if err != nil {
		return nil, err
	}
	data, err := copyMapped(int(f.Fd()), off, n)
	if err != nil {
		return nil, err
	}
	shmUnlink(name)
	return data, nil
}

// copyMapped survives a program that shrinks the object meanwhile.
func copyMapped(fd int, off, n int64) (data []byte, err error) {
	m, err := syscall.Mmap(fd, 0, int(off+n), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	defer func() { _ = syscall.Munmap(m) }()
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() {
		if recover() != nil {
			data, err = nil, errSource
		}
	}()
	return append([]byte(nil), m[off:]...), nil
}

// createShm makes an object for tests, which cannot use cgo themselves.
func createShm(name string, content []byte) error {
	f, err := shmOpen(name, os.O_RDWR|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Truncate(int64(len(content))); err != nil {
		return err
	}
	m, err := syscall.Mmap(int(f.Fd()), 0, len(content), syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return err
	}
	copy(m, content)
	return syscall.Munmap(m)
}
