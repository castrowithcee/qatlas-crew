package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
)

// Sum is the SHA-256 of the content of the file rel in hexadecimal digits. A file that changes meanwhile gives
// ErrChanged.
func (t *Tree) Sum(ctx context.Context, rel string) (string, error) {
	f, before, err := t.open(rel, false)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	hash, buffer := sha256.New(), make([]byte, 256<<10)
	for err == nil {
		if err = ctx.Err(); err != nil {
			return "", err
		}
		var n int
		n, err = f.Read(buffer)
		hash.Write(buffer[:n])
	}
	if !errors.Is(err, io.EOF) {
		return "", err
	}
	if after, err := f.Stat(); err != nil || sizeAndTime(after) != sizeAndTime(before) {
		return "", ErrChanged
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
