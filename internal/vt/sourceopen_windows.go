package vt

import "os"

// openSource opens a path that allowedPath has passed, so it is no pipe.
func openSource(path string) (*os.File, error) { return os.Open(path) }

// readShm: libghostty has no shared memory on Windows either.
func readShm(string, int64, int64) ([]byte, error) { return nil, errSource }
