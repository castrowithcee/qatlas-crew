package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/news"
	"github.com/castrowithcee/qatlas-crew/internal/release"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

const (
	// lookAge is how long the answer of a look is used before the release server is asked again.
	lookAge = 12 * time.Hour

	lookFormat = 1
	lookFile   = "update.json"
)

// lastLook is what all clients remember of the last look for a new version.
type lastLook struct {
	Checked time.Time `json:"checked"`
	Running string    `json:"running"` // the version that looked
	Latest  string    `json:"latest,omitempty"`
	Newer   bool      `json:"newer,omitempty"`
}

// looker looks for new versions and remembers the answers in file.
type looker struct {
	file, running string
	now           func() time.Time
	enabled       func() bool // of the settings, nil for yes
	check         func() (latest string, newer bool, err error)
}

// updates is how the client below l learns about new versions. It is called before the server saves anything there,
// because it tells a new user by that.
func updates(l store.Layout, enabled func() bool) *ui.Updates {
	lk := looker{
		file: filepath.Join(l.Cache(), lookFile), running: buildinfo.Version, now: time.Now, enabled: enabled,
		check: func() (string, bool, error) {
			up, err := release.New()
			if err != nil {
				return "", false, err
			}
			return up.Check(context.Background())
		},
	}
	return &ui.Updates{
		Running: buildinfo.Version, Look: lk.look, Own: news.Text,
		Seen: newsAtStart(l, buildinfo.Version, l.Unused()),
		Notes: func(version string) (string, error) {
			up, err := release.New()
			if err != nil {
				return "", err
			}
			return up.News(context.Background(), version)
		},
		Newer: func() string {
			if buildinfo.Version == "dev" {
				return ""
			}
			return lk.newer()
		},
		Installable: func() error {
			up, err := release.New()
			if err != nil {
				return err
			}
			return up.Installable()
		},
	}
}

// read returns what was remembered for this version. writable is false for a file of a format this version does not
// know.
func (l looker) read() (last lastLook, writable bool) {
	err := store.ReadState(l.file, lookFormat, &last)
	var format *store.FormatError
	if err != nil || last.Running != l.running {
		last = lastLook{}
	}
	return last, !errors.As(err, &format)
}

// look asks the release server and remembers the answer. After a failure the time is remembered too, so that a
// machine without a network does not ask at every start.
func (l looker) look() (string, bool, error) {
	last, writable := l.read()
	latest, newer, err := l.check()
	if err == nil {
		last.Latest, last.Newer = latest, newer
	}
	last.Checked, last.Running = l.now(), l.running
	// A failed write only means that the next client asks again. WriteState keeps a file of an unknown format.
	if writable && os.MkdirAll(filepath.Dir(l.file), 0o700) == nil {
		_ = store.WriteState(l.file, lookFormat, last)
	}
	return latest, newer, err
}

// newer is a newer version, "" for none. It asks the release server only if nobody has for a while, and not at all
// next to a file it could not remember the answer in.
func (l looker) newer() string {
	if l.enabled != nil && !l.enabled() {
		return ""
	}
	last, writable := l.read()
	if !writable {
		return ""
	}
	if age := l.now().Sub(last.Checked); age < 0 || age >= lookAge {
		_, _, _ = l.look()
		last, _ = l.read()
	}
	if !last.Newer {
		return ""
	}
	return last.Latest
}
