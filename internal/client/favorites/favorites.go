// Package favorites is the list of bookmarks that the Files window shares with other programs, in one YAML file.
// It tells which machine each one is about. Every function that takes a context reads the file and may run ssh, so
// none belongs on the path of drawing or input.
package favorites

import (
	"context"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	kit "github.com/castrowithcee/qatlas-kit/favorites"
	"github.com/castrowithcee/qatlas-kit/fsys"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

// Machine is one crew knows. This one has an empty ID and an empty Target.
type Machine struct{ ID, Target, Config string }

// Resolve says what a destination stands for, see remote.SSH.Resolve.
type Resolve func(ctx context.Context, target, config string) (remote.Endpoint, error)

// Entry is a favorite with the machine it is on, if crew knows that.
type Entry struct {
	kit.Favorite
	Machine string
	Known   bool
}

// Book is the file with what ssh has said about the destinations in it.
type Book struct {
	file    string
	resolve Resolve

	mu   sync.Mutex
	said map[Machine]*remote.Endpoint // nil if ssh could not say
}

// New prepares the file at file, which may not exist. It reads nothing. Without resolve only equal names match.
func New(file string, resolve Resolve) *Book {
	return &Book{file: file, resolve: resolve, said: map[Machine]*remote.Endpoint{}}
}

// Stamp changes when the file does.
func (b *Book) Stamp() string {
	info, err := os.Stat(b.file)
	switch {
	case os.IsNotExist(err):
		return "none"
	case err != nil:
		return err.Error()
	}
	return info.Mode().Type().String() + " " + strconv.FormatInt(info.Size(), 10) + " " +
		strconv.FormatInt(info.ModTime().UnixNano(), 10)
}

// Read returns the favorites in their order. A file that cannot be read is left as it is.
func (b *Book) Read(ctx context.Context, machines []Machine) ([]Entry, error) {
	list, err := kit.Open(b.file, kit.Options{})
	if err != nil {
		return nil, err
	}
	all, err := list.Load()
	if err != nil {
		return nil, err
	}
	out := make([]Entry, len(all))
	for i, f := range all {
		out[i] = Entry{Favorite: f}
		out[i].Machine, out[i].Known = b.machine(ctx, f.Host, machines)
	}
	return out, nil
}

// Add puts the path of a machine at the end, unless it is there already, by whatever name.
func (b *Book) Add(ctx context.Context, machines []Machine, on Machine, home, at string, kind kit.Kind) error {
	entries, err := b.Read(ctx, machines)
	if err != nil || slices.ContainsFunc(entries, func(e Entry) bool { return e.Is(on.ID, home, at) }) {
		return err
	}
	list, err := kit.Open(b.file, kit.Options{})
	if err != nil {
		return err
	}
	return list.Set(kit.Place{Host: hostName(on.Target), Home: home, Path: at}, kind, "", nil)
}

// Remove drops every favorite for the path of a machine, however the machine is named there.
func (b *Book) Remove(ctx context.Context, machines []Machine, machine, home, at string) error {
	entries, err := b.Read(ctx, machines)
	if err != nil {
		return err
	}
	list, err := kit.Open(b.file, kit.Options{})
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Is(machine, home, at) {
			if err := list.Remove(e.Location); err != nil {
				return err
			}
		}
	}
	return nil
}

// Is reports that e is about the absolute path at of the machine, as Slashed writes it.
func (e Entry) Is(machine, home, at string) bool {
	full := e.Full(home)
	return e.Known && e.Machine == machine && full != "" && full == path.Clean(at)
}

// Full is the absolute path of e, "" where that needs a home that is not known.
func (e Entry) Full(home string) string {
	if home == "" && !strings.HasPrefix(e.Path, "/") {
		return ""
	}
	return fsys.ExpandHome(home, e.Path)
}

func (b *Book) machine(ctx context.Context, host string, machines []Machine) (string, bool) {
	for _, m := range machines {
		if m.Target == host || m.Target != "" && hostName(m.Target) == host {
			return m.ID, true
		}
	}
	if host == "" {
		return "", false
	}
	want := b.ask(ctx, host, "")
	for _, m := range machines {
		if want == nil || m.Target == "" {
			continue
		}
		if got := b.ask(ctx, m.Target, m.Config); got != nil && *got == *want {
			return m.ID, true
		}
	}
	return "", false
}

// ask resolves a destination once.
func (b *Book) ask(ctx context.Context, target, config string) *remote.Endpoint {
	if b.resolve == nil {
		return nil
	}
	key := Machine{Target: target, Config: config}
	b.mu.Lock()
	defer b.mu.Unlock()
	if said, ok := b.said[key]; ok {
		return said
	}
	var out *remote.Endpoint
	e, err := b.resolve(ctx, target, config)
	if err == nil {
		out = &e
	}
	if ctx.Err() == nil {
		b.said[key] = out
	}
	return out
}

// hostName is a target as the file names a host: a URI without a port becomes user@host, which every program reads.
func hostName(target string) string {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "ssh" || u.Port() != "" || u.Hostname() == "" {
		return target
	}
	if u.User != nil {
		return u.User.Username() + "@" + u.Hostname()
	}
	return u.Hostname()
}

// Slashed writes a path of a machine as the file does: that of a drive as "/C:/folder".
func Slashed(native string) string {
	if len(native) >= 2 && native[1] == ':' {
		return "/" + strings.ReplaceAll(native, `\`, "/")
	}
	return native
}

// Native is the way back from Slashed.
func Native(slashed string) string {
	if len(slashed) >= 3 && slashed[0] == '/' && slashed[2] == ':' {
		rest := slashed[1:]
		if len(rest) == 2 {
			rest += "/"
		}
		return strings.ReplaceAll(rest, "/", `\`)
	}
	return slashed
}
