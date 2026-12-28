package vt

import (
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// tempMarker must be in the path of a temporary file, says the Kitty protocol.
const tempMarker = "tty-graphics-protocol"

var errSource = errors.New("vt: unusable image source")

// temporaryDirs are the folders a temporary file is removed from: those
// libghostty knows, and the one of this system.
var temporaryDirs = func() []string {
	dirs := []string{os.TempDir()}
	if runtime.GOOS != "windows" {
		dirs = append(dirs, "/tmp", "/dev/shm")
	}
	return dirs
}

// readSource returns the data a command names. Names and paths come from any
// program and are not trusted.
func readSource(k map[string]string, payload []byte, extra ...string) ([]byte, error) {
	name, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(string(payload), "="))
	if err != nil || len(name) == 0 || slices.Contains(name, 0) {
		return nil, errSource
	}
	off, size := number(k, "O"), number(k, "S")
	switch k["t"] {
	case "f":
		return readFile(string(name), false, off, size)
	case "t":
		return readFile(string(name), true, off, size, extra...)
	}
	if size == 0 {
		size = rawSize(k)
	}
	return readShm(string(name), off, size)
}

// number returns a key of a command, 0 if it is missing and -1 if it is no
// number that libghostty takes.
func number(k map[string]string, key string) int64 {
	v, ok := k[key]
	if !ok {
		return 0
	}
	n, err := strconv.ParseUint(v, 10, 32)
	if err != nil {
		return -1
	}
	return int64(n)
}

// rawSize is the length of uncompressed pixels, 0 if the data tells it. Shared
// memory is larger than its content, as it comes in pages.
func rawSize(k map[string]string) int64 {
	depth := map[string]int64{"": 4, "32": 4, "24": 3}[k["f"]]
	w, h := number(k, "s"), number(k, "v")
	if k["o"] != "" || w < 0 || h < 0 || w > maxImageSide || h > maxImageSide {
		return 0
	}
	return w * h * depth
}

// readLength returns how many bytes to read at off of total. size is 0 for the rest.
func readLength(total, off, size int64) (int64, error) {
	if off < 0 || size < 0 || off > total {
		return 0, errSource
	}
	n := size
	if n == 0 {
		n = total - off
	}
	if n <= 0 || n > total-off || n > MaxImageBytes {
		return 0, errSource
	}
	return n, nil
}

// readFile reads a regular file. A temporary one is removed afterwards.
func readFile(path string, temporary bool, off, size int64, extra ...string) ([]byte, error) {
	data, info, resolved, err := readRegular(path, temporary, off, size, extra...)
	if err != nil {
		return nil, err
	}
	// Only the very file that was read, and no link.
	if now, err := os.Lstat(resolved); temporary && err == nil && os.SameFile(now, info) {
		_ = os.Remove(resolved)
	}
	return data, nil
}

// readRegular also returns what was read and where it is, without links.
func readRegular(path string, temporary bool, off, size int64, extra ...string) ([]byte, os.FileInfo, string, error) {
	// Looked at before it is opened: to open a device can have effects.
	if !allowedPath(path) {
		return nil, nil, "", errSource
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return nil, nil, "", errSource
	}
	f, err := openSource(path) // never waits for a pipe
	if err != nil {
		return nil, nil, "", err
	}
	defer f.Close()
	// From here on only the opened file counts, whatever the path leads to.
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, nil, "", errSource
	}
	resolved, err := resolve(path, info)
	if err != nil || temporary && !isTemporary(resolved, extra...) {
		return nil, nil, "", errSource
	}
	n, err := readLength(info.Size(), off, size)
	if err != nil {
		return nil, nil, "", err
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(io.NewSectionReader(f, off, n), data); err != nil {
		return nil, nil, "", err
	}
	return data, info, resolved, nil
}

// resolve returns the path of the opened file without links, and refuses the
// folders of the system.
func resolve(path string, opened os.FileInfo) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || !allowedPath(resolved) {
		return "", errSource
	}
	if now, err := os.Stat(resolved); err != nil || !os.SameFile(now, opened) {
		return "", errSource
	}
	return resolved, nil
}

func allowedPath(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	if runtime.GOOS == "windows" {
		return localWindowsPath(path)
	}
	return !strings.HasPrefix(path, "/proc/") && !strings.HasPrefix(path, "/sys/") &&
		(!strings.HasPrefix(path, "/dev/") || strings.HasPrefix(path, "/dev/shm/"))
}

// localWindowsPath allows a path on a drive only. To open a path of a server
// signs in to it, and device names reach pipes and volumes.
func localWindowsPath(path string) bool {
	if len(path) < 3 || path[1] != ':' || path[2] != '\\' && path[2] != '/' {
		return false
	}
	if d := path[0] | 0x20; d < 'a' || d > 'z' {
		return false
	}
	for _, part := range strings.FieldsFunc(path[3:], func(r rune) bool { return r == '\\' || r == '/' }) {
		if isDeviceName(part) {
			return false
		}
	}
	return true
}

func isDeviceName(part string) bool {
	name, _, _ := strings.Cut(part, ".")
	name, _, _ = strings.Cut(name, ":")
	name = strings.ToUpper(strings.TrimRight(name, " "))
	switch name {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	port, ok := strings.CutPrefix(name, "COM")
	if !ok {
		port, ok = strings.CutPrefix(name, "LPT")
	}
	return ok && len([]rune(port)) == 1 && strings.ContainsAny(port, "0123456789¹²³")
}

// isTemporary reports whether the file at the resolved path may be removed.
func isTemporary(path string, extra ...string) bool {
	if !strings.Contains(path, tempMarker) {
		return false
	}
	for _, dir := range append(temporaryDirs(), extra...) {
		if dir == "" {
			continue
		}
		// The temporary folder of macOS is behind a link.
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(real, path)
		if err == nil && rel != "." && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}
