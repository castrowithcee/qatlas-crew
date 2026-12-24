package cli

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const newsFormat = 1

// seenNews is the version whose news the user has had, and the one before it.
type seenNews struct {
	Version string `json:"version"`
	Since   string `json:"since,omitempty"`
}

// seeNews notes that the news of running are seen. since is the version the user had before, "" if unknown. due
// is true for one caller after a change of the version, and for none if that cannot be remembered.
func seeNews(l store.Layout, running string) (since string, due bool) {
	if os.MkdirAll(l.State(), 0o700) != nil {
		return "", false
	}
	// Whoever does not get the lock leaves the news to the client that holds it.
	release, ok, err := session.TryLock(filepath.Join(l.State(), store.NewsLockFile))
	if err != nil || !ok {
		return "", false
	}
	defer release()
	file := filepath.Join(l.State(), store.NewsFile)
	var seen seenNews
	err = store.ReadState(file, newsFormat, &seen)
	var format *store.FormatError
	switch {
	case errors.As(err, &format):
		return "", false
	case err != nil:
		seen = seenNews{} // missing or broken
	case seen.Version == running:
		return seen.Since, false
	}
	if store.WriteState(file, newsFormat, seenNews{Version: running, Since: seen.Version}) != nil {
		return "", false
	}
	return seen.Version, true
}

// newsAtStart is how the client learns what to show of the news of its own program, nil for nothing. Whoever
// is new has no news: their version counts as seen at once, before another client can ask.
func newsAtStart(l store.Layout, running string, newUser bool) func() (string, bool) {
	switch {
	case running == "dev":
		return nil
	case newUser:
		seeNews(l, running)
		return nil
	}
	return func() (string, bool) { return seeNews(l, running) }
}
