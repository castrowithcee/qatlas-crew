package files

import (
	"io/fs"
	"syscall"
)

const openFlags = 0

// hiddenAttr reports the hidden mark of the system.
func hiddenAttr(info fs.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&syscall.FILE_ATTRIBUTE_HIDDEN != 0
}
