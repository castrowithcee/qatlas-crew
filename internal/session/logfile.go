package session

import (
	"os"
	"sync"
)

const (
	maxLog = 1 << 20
	oldLog = ".1" // suffix of the file that holds what was logged before
)

// openLogFile opens a log for appending, readable only by this user.
func openLogFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// logWriter appends to a log file and keeps it below max bytes. A full file is
// copied to one with the suffix oldLog and emptied. It is not renamed, because
// the standard error stream of the process stays connected to it.
type logWriter struct {
	mu   sync.Mutex
	f    *os.File
	path string
	max  int64
}

func (w *logWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if st, err := w.f.Stat(); err == nil && st.Size() > 0 && st.Size()+int64(len(p)) > w.max {
		if old, err := os.ReadFile(w.path); err == nil {
			_ = os.WriteFile(w.path+oldLog, old, 0o600)
		}
		if err := os.Truncate(w.path, 0); err != nil {
			return 0, err // rather lose a line than fill the disk
		}
	}
	return w.f.Write(p)
}
