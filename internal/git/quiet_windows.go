package git

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// changeWatch tells whether anything has changed below some folders. Windows watches a whole tree for one handle,
// which is far cheaper than starting git.
type changeWatch struct{ handles []windows.Handle }

// watchChanges is nil if the folders cannot be watched. Those of other machines are left out, because their server
// may tell nothing.
func watchChanges(dirs ...string) *changeWatch {
	const what = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
		windows.FILE_NOTIFY_CHANGE_ATTRIBUTES | windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE
	w := &changeWatch{}
	for _, dir := range dirs {
		volume, err := windows.UTF16PtrFromString(filepath.VolumeName(dir) + `\`)
		if err != nil || windows.GetDriveType(volume) != windows.DRIVE_FIXED {
			w.close()
			return nil
		}
		h, err := windows.FindFirstChangeNotification(dir, true, what)
		if err != nil {
			w.close()
			return nil
		}
		w.handles = append(w.handles, h)
	}
	return w
}

// quiet reports that nothing has changed since the last call, or since the start.
func (w *changeWatch) quiet() bool {
	quiet := true
	for _, h := range w.handles {
		if event, err := windows.WaitForSingleObject(h, 0); err == nil && event == uint32(windows.WAIT_TIMEOUT) {
			continue
		}
		quiet = false
		// If this fails, the handle stays signaled, and nothing is quiet again.
		_ = windows.FindNextChangeNotification(h)
	}
	return quiet
}

func (w *changeWatch) close() {
	for _, h := range w.handles {
		_ = windows.FindCloseChangeNotification(h)
	}
	w.handles = nil
}
