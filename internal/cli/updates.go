package cli

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/news"
	"github.com/castrowithcee/qatlas-crew/internal/release"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

const (
	// lookAge is how long the answer of a look is used before the release server is asked again.
	lookAge = 12 * time.Hour
	// clientWait bounds a look that nobody waits for at the start.
	clientWait = 20 * time.Second

	lookFormat = 1
	lookFile   = "update.json"
)

// lastLook is what all clients remember of the last look for a new version.
type lastLook struct {
	Checked time.Time `json:"checked"`
	Running string    `json:"running"`           // the version that looked
	Preview bool      `json:"preview,omitempty"` // whether release candidates were taken too
	Latest  string    `json:"latest,omitempty"`
	Newer   bool      `json:"newer,omitempty"`
}

// looker looks for new versions and remembers the answers in file.
type looker struct {
	file, running string
	now           func() time.Time
	age           time.Duration // how long an answer is used, 0 for lookAge
	enabled       func() bool   // of the settings, nil for yes
	preview       func() bool   // of the settings, nil for no
	check         func() (latest string, newer bool, err error)
}

// newLooker asks the release server with the settings of this machine, nil for the defaults, and gives it up after
// wait.
func newLooker(l store.Layout, settings func() config.Config, wait time.Duration) looker {
	if settings == nil {
		settings = config.Default
	}
	preview := func() bool { return settings().PreviewChannel() }
	return looker{
		file: filepath.Join(l.Cache(), lookFile), running: buildinfo.Version, now: time.Now, preview: preview,
		enabled: func() bool { return settings().UpdateCheck },
		check: func() (string, bool, error) {
			up, err := release.New()
			if err != nil {
				return "", false, err
			}
			up.Preview(preview())
			ctx, cancel := context.WithTimeout(context.Background(), wait)
			defer cancel()
			return up.Check(ctx)
		},
	}
}

// updates is how the client below l learns about new versions. It is called before the server saves anything there,
// because it tells a new user by that.
func updates(l store.Layout, settings func() config.Config) *ui.Updates {
	lk := newLooker(l, settings, clientWait)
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

func (l looker) previews() bool { return l.preview != nil && l.preview() }

// read returns what was remembered for this version and channel. writable is false for a file of a format this version
// does not know.
func (l looker) read() (last lastLook, writable bool) {
	err := store.ReadState(l.file, lookFormat, &last)
	var format *store.FormatError
	if err != nil || last.Running != l.running || last.Preview != l.previews() {
		last = lastLook{}
	}
	return last, !errors.As(err, &format)
}

// look asks the release server and remembers the answer. After a failure the time is remembered too, so that a
// machine without a network does not ask at every start.
func (l looker) look() (string, bool, error) {
	last, writable := l.read()
	preview := l.previews()
	latest, newer, err := l.check()
	if err == nil {
		last.Latest, last.Newer = latest, newer
	}
	last.Checked, last.Running, last.Preview = l.now(), l.running, preview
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
	if age := l.now().Sub(last.Checked); age < 0 || age >= cmp.Or(l.age, lookAge) {
		_, _, _ = l.look()
		last, _ = l.read()
	}
	if !last.Newer {
		return ""
	}
	return last.Latest
}
