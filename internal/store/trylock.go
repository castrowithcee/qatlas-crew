package store

import "os"

// TryLock takes the lock of the file at path, which it creates, without waiting. ok is false if another process has
// it. The lock ends with release or with the process.
func TryLock(path string) (release func(), ok bool, err error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, false, err
	}
	if ok, err = lockNow(f); !ok {
		_ = f.Close()
		return nil, false, err
	}
	return func() { _ = f.Close() }, true, nil
}
