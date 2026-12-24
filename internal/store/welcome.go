package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// welcomeFile says that qcrew has greeted its user.
const welcomeFile = "welcome.json"

// NewsFile and NewsLockFile in State say which news the user has seen. They do not make the home used, because
// they are written for a new user before anything else.
const (
	NewsFile     = "news.json"
	NewsLockFile = "news.lock"
)

// Unused reports whether nothing was ever saved below this home, so that whoever opens qcrew does so for the first
// time.
func (l Layout) Unused() bool {
	entries, err := os.ReadDir(l.State())
	entries = slices.DeleteFunc(entries, func(e os.DirEntry) bool { return e.Name() == NewsFile || e.Name() == NewsLockFile })
	return len(entries) == 0 && (err == nil || errors.Is(err, os.ErrNotExist))
}

// Greet remembers that the user was greeted. It returns true for one caller only, and for none if that cannot be
// remembered.
func (l Layout) Greet() bool {
	f, err := os.OpenFile(filepath.Join(l.State(), welcomeFile), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return false
	}
	// The file itself is the mark, its content only names the format.
	_, _ = f.WriteString(`{"format":1,"data":{}}`)
	_ = f.Close()
	return true
}
