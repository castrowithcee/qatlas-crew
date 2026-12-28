package remote

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	directoryFormat = 1
	// configFormat is written once a machine has an ssh configuration file of its
	// own, so that a version without that refuses the list instead of dropping it.
	configFormat = 2
	// lockPatience is how long a change waits for another one.
	lockPatience = 10 * time.Second
	lockInterval = 20 * time.Millisecond
)

// ErrUnknownMachine means that no saved machine has that name or id.
var ErrUnknownMachine = errors.New("no such machine")

// ErrNameTaken means that another machine has the name.
var ErrNameTaken = errors.New("already exists")

type directory struct {
	Machines []Machine `json:"machines"`
}

func directoryFile(l store.Layout) string { return filepath.Join(l.State(), "machines.json") }

// Machines returns the saved machines in the order they were added.
func Machines(l store.Layout) ([]Machine, error) {
	var out []Machine
	err := locked(l, func() error {
		d, err := load(l)
		out = d.Machines
		return err
	})
	return out, err
}

// Watch tells of changes of the directory, whoever makes them.
type Watch struct {
	Layout store.Layout
	seen   stamp
}

// stamp is how the file was at the last good look. Every change replaces it.
type stamp struct {
	exists bool
	at     time.Time
	size   int64
}

// Machines returns the saved machines if they may have changed since the last
// call. An error comes back with every call until it is mended. While no machine
// was ever saved, nothing but the existence of the file is looked at.
func (w *Watch) Machines() (all []Machine, changed bool, err error) {
	info, err := os.Stat(directoryFile(w.Layout))
	if errors.Is(err, os.ErrNotExist) {
		changed = w.seen.exists
		w.seen = stamp{}
		return nil, changed, nil
	}
	if err != nil {
		return nil, false, err
	}
	now := stamp{true, info.ModTime(), info.Size()}
	if now == w.seen {
		return nil, false, nil
	}
	w.seen = stamp{exists: true}
	if all, err = Machines(w.Layout); err != nil {
		return nil, false, err
	}
	w.seen = now
	return all, true, nil
}

// Find returns the machine with this id or name.
func Find(l store.Layout, ref string) (Machine, error) {
	all, err := Machines(l)
	if err != nil {
		return Machine{}, err
	}
	i, err := index(all, ref)
	if err != nil {
		return Machine{}, err
	}
	return all[i], nil
}

// Add saves a new, enabled machine. An empty sessionName means the default session.
// sshConfig is the file of its own that ssh reads for it, see OwnSSHConfig.
func Add(l store.Layout, name, target, sessionName string, sshConfig ...string) (Machine, error) {
	if sessionName == "" {
		sessionName = session.Default
	}
	id, err := newID()
	if err != nil {
		return Machine{}, err
	}
	m := Machine{ID: id, Name: strings.TrimSpace(name), Target: target, Session: sessionName, Enabled: true,
		SSHConfig: strings.Join(sshConfig, "")}
	if err := m.validate(l); err != nil {
		return Machine{}, err
	}
	err = change(l, func(d *directory) error {
		if len(d.Machines) >= MaxMachines {
			return fmt.Errorf("at most %d machines can be saved", MaxMachines)
		}
		if err := nameFree(d.Machines, m.Name, m.ID); err != nil {
			return err
		}
		d.Machines = append(d.Machines, m)
		return nil
	})
	if err != nil {
		return Machine{}, err
	}
	return m, nil
}

// CanAdd says why Add would refuse such a machine, so that a caller learns it
// before it reaches the target.
func CanAdd(l store.Layout, name, target, sessionName string, sshConfig ...string) error {
	m := Machine{ID: strings.Repeat("0", 32), Name: strings.TrimSpace(name), Target: target, Session: sessionName,
		SSHConfig: strings.Join(sshConfig, "")}
	if err := m.validate(l); err != nil {
		return err
	}
	all, err := Machines(l)
	if err != nil {
		return err
	}
	if len(all) >= MaxMachines {
		return fmt.Errorf("at most %d machines can be saved", MaxMachines)
	}
	return nameFree(all, m.Name, m.ID)
}

// Rename gives the machine ref another name.
func Rename(l store.Layout, ref, name string) (Machine, error) {
	name = strings.TrimSpace(name)
	if err := checkName(name); err != nil {
		return Machine{}, err
	}
	return edit(l, ref, func(d *directory, i int) error {
		if err := nameFree(d.Machines, name, d.Machines[i].ID); err != nil {
			return err
		}
		d.Machines[i].Name = name
		return nil
	})
}

// SetEnabled switches the machine ref on or off.
func SetEnabled(l store.Layout, ref string, on bool) (Machine, error) {
	return edit(l, ref, func(d *directory, i int) error {
		d.Machines[i].Enabled = on
		return nil
	})
}

// SetAutoUpdate has the machine ref follow the setting of automatic updates again, or be left out of them.
func SetAutoUpdate(l store.Layout, ref string, on bool) (Machine, error) {
	return edit(l, ref, func(d *directory, i int) error {
		d.Machines[i].NoAutoUpdate = !on
		return nil
	})
}

// Remove deletes the machine ref and returns what it was.
func Remove(l store.Layout, ref string) (Machine, error) {
	var gone Machine
	err := change(l, func(d *directory) error {
		i, err := index(d.Machines, ref)
		if err != nil {
			return err
		}
		gone = d.Machines[i]
		d.Machines = slices.Delete(d.Machines, i, i+1)
		return nil
	})
	return gone, err
}

func edit(l store.Layout, ref string, f func(d *directory, i int) error) (Machine, error) {
	var out Machine
	err := change(l, func(d *directory) error {
		i, err := index(d.Machines, ref)
		if err != nil {
			return err
		}
		if err := f(d, i); err != nil {
			return err
		}
		out = d.Machines[i]
		return nil
	})
	return out, err
}

// index prefers the id, so that no name can stand in for another machine.
func index(all []Machine, ref string) (int, error) {
	i := slices.IndexFunc(all, func(m Machine) bool { return m.ID == ref })
	if i < 0 {
		i = slices.IndexFunc(all, func(m Machine) bool { return m.Name == ref })
	}
	if i < 0 {
		return 0, fmt.Errorf("%w: %q", ErrUnknownMachine, ref)
	}
	return i, nil
}

func nameFree(all []Machine, name, id string) error {
	if slices.ContainsFunc(all, func(m Machine) bool { return m.Name == name && m.ID != id }) {
		return fmt.Errorf("a machine named %q %w", name, ErrNameTaken)
	}
	return nil
}

// load reads and checks the file. The caller holds the lock: Windows cannot
// replace a file that another process is reading.
func load(l store.Layout) (directory, error) {
	var d directory
	path := directoryFile(l)
	err := store.ReadState(path, configFormat, &d, directoryFormat)
	if errors.Is(err, os.ErrNotExist) {
		return directory{}, nil
	}
	if err != nil {
		return directory{}, err
	}
	// The file can be edited by hand, and its targets reach ssh.
	if len(d.Machines) > MaxMachines {
		return directory{}, fmt.Errorf("%s holds more than %d machines", path, MaxMachines)
	}
	ids := map[string]bool{}
	for _, m := range d.Machines {
		err := m.validate(l)
		if err == nil && ids[m.ID] {
			err = fmt.Errorf("machine id %s appears twice", m.ID)
		}
		if err == nil {
			err = nameFree(d.Machines, m.Name, m.ID)
		}
		if err != nil {
			return directory{}, fmt.Errorf("%s: %w. Correct the file or move it away to start fresh", path, err)
		}
		ids[m.ID] = true
	}
	return d, nil
}

func change(l store.Layout, f func(*directory) error) error {
	return locked(l, func() error {
		d, err := load(l)
		if err != nil {
			return err
		}
		if err := f(&d); err != nil {
			return err
		}
		format, other := directoryFormat, configFormat
		if slices.ContainsFunc(d.Machines, func(m Machine) bool { return m.SSHConfig != "" }) {
			format, other = other, format
		}
		return store.WriteState(directoryFile(l), format, d, other)
	})
}

// locked runs f while no other process or goroutine works with the directory.
func locked(l store.Layout, f func() error) error {
	if err := l.Ensure(); err != nil {
		return err
	}
	path := filepath.Join(l.Run(), "machines.lock")
	for end := time.Now().Add(lockPatience); ; time.Sleep(lockInterval) {
		release, ok, err := session.TryLock(path)
		if err != nil {
			return err
		}
		if ok {
			defer release()
			return f()
		}
		if time.Now().After(end) {
			return errors.New("the list of machines is in use by another process")
		}
	}
}

// Saved is Machines for a caller that must change nothing: it creates no folder and takes no lock. Every change
// replaces the file at once, so it never reads half of one.
func Saved(l store.Layout) ([]Machine, error) {
	d, err := load(l)
	return d.Machines, err
}
