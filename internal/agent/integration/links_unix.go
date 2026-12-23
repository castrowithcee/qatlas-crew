//go:build !windows

package integration

import (
	"os"
	"syscall"
)

func linkCount(_ string, info os.FileInfo) (uint64, error) {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Nlink), nil //nolint:unconvert // its size differs between systems
	}
	return 1, nil
}
