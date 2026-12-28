// Package integration installs the hooks and plugins through which agents report their
// sessions to qcrew. It works on the machine of the server, where the agents
// are, and takes everything about that machine from an Env.
//
// The files, the entries and the states follow herdr (src/integration and its
// tests, Apache-2.0, see THIRD_PARTY_NOTICES.md).
package integration

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Env is the machine the agents are on.
type Env struct {
	GOOS string
	Home string
	// Vars are the environment variables, with upper case names on Windows.
	Vars map[string]string
}

// FromEnviron makes an Env of a list such as os.Environ.
func FromEnviron(goos string, environ []string) Env {
	e := Env{GOOS: goos, Vars: map[string]string{}}
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if goos == "windows" {
			k = strings.ToUpper(k)
		}
		if ok && k != "" {
			e.Vars[k] = v
		}
	}
	if e.Home = e.Vars["HOME"]; e.Home == "" && goos == "windows" {
		e.Home = e.Vars["USERPROFILE"]
	}
	return e
}

// State is how an integration stands on a machine.
type State string

const (
	Installed State = "installed"
	Outdated  State = "outdated"
	Available State = "available" // the agent is there, the integration is not
	NotFound  State = "not found"
)

// Status is an integration and its state.
type Status struct {
	ID      string
	Name    string
	State   State
	Found   bool   // the agent is on the machine
	Version int    // of the installed hook script, 0 for none
	Dir     string // settings folder of the agent
	// Problem says why the files cannot be changed, "" if they can.
	Problem string
}

// Action is what happens to a file.
type Action string

const (
	Create Action = "create"
	Modify Action = "modify"
	Delete Action = "delete"
)

// Change is one file an installation or removal touches.
type Change struct {
	Path   string
	Action Action
	// Backup is the folder that gets a copy of the file first, "" for none.
	// The last 10 copies of a file are kept there, readable by the user only.
	Backup string
}

// Statuses returns every integration this system can have.
func Statuses(e Env) []Status {
	out := make([]Status, 0, len(targets))
	for _, t := range targets {
		if t.supported(e.GOOS) {
			out = append(out, t.status(e))
		}
	}
	return out
}

// Preview returns what Install, or with remove Remove, would change. It
// writes nothing.
func Preview(e Env, id string, remove bool) ([]Change, error) {
	edits, err := planFor(e, id, remove)
	return changes(edits), err
}

// Install installs or updates an integration and returns what it changed.
func Install(e Env, id string) ([]Change, error) { return run(e, id, false) }

// Remove removes an integration and returns what it changed.
func Remove(e Env, id string) ([]Change, error) { return run(e, id, true) }

func run(e Env, id string, remove bool) ([]Change, error) {
	edits, err := planFor(e, id, remove)
	if err != nil {
		return nil, err
	}
	if err := apply(edits); err != nil {
		return nil, err
	}
	return changes(edits), nil
}

func planFor(e Env, id string, remove bool) ([]*edit, error) {
	for _, t := range targets {
		if t.id != id {
			continue
		}
		if !t.supported(e.GOOS) {
			return nil, fmt.Errorf("%s has no integration on %s", t.name, e.GOOS)
		}
		if !remove {
			if err := t.checkVersion(e); err != nil {
				return nil, err
			}
		}
		return t.plan(e, remove)
	}
	return nil, fmt.Errorf("unknown integration %q", id)
}

func changes(edits []*edit) []Change {
	var out []Change
	for _, f := range edits {
		if !f.changed() {
			continue
		}
		c := Change{Path: f.path, Action: Modify}
		switch {
		case f.remove:
			c.Action = Delete
		case !f.exists:
			c.Action = Create
		}
		if f.store != nil && f.exists && !f.remove {
			c.Backup = filepath.Join(filepath.Dir(f.path), "backups")
		}
		out = append(out, c)
	}
	return out
}

func (t target) status(e Env) Status {
	s := Status{ID: t.id, Name: t.name, State: NotFound}
	dir, err := t.dir(e)
	if err != nil {
		s.Problem = err.Error()
		return s
	}
	s.Dir = dir
	s.Found = t.found(e, dir)
	version, installed := scriptVersion(t.own(e, dir)[0].path, t.id)
	switch {
	case installed:
		s.State, s.Version = Installed, version
		if version > t.version {
			return s // a newer qcrew installed it
		}
	case s.Found:
		s.State = Available
	default:
		return s
	}
	edits, err := t.plan(e, false)
	if err != nil {
		s.Problem = err.Error()
	}
	if installed && (err != nil || len(changes(edits)) > 0) {
		s.State = Outdated
	}
	return s
}

// scriptVersion reads the hook script or plugin at path; false if it is not ours.
func scriptVersion(path, id string) (int, bool) {
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return 0, false
	}
	data, err := os.ReadFile(path)
	if err != nil || !ownScript(data, id) {
		return 0, false
	}
	for _, line := range strings.Split(string(data), "\n") {
		comment, v, ok := strings.Cut(strings.TrimSpace(line), " QCREW_INTEGRATION_VERSION=")
		if ok && (comment == "#" || comment == "//") {
			n, _ := strconv.Atoi(strings.TrimSpace(v))
			return n, true
		}
	}
	return 0, true
}

func (t target) plan(e Env, remove bool) ([]*edit, error) {
	dir, err := t.dir(e)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(dir); (err != nil || !info.IsDir()) && (remove || !t.createsDir || !t.found(e, dir)) {
		if remove {
			return nil, nil
		}
		return nil, fmt.Errorf("%s settings folder not found at %s; install and start %s first", t.name, dir, t.name)
	}
	if remove {
		return t.planRemoval(e, dir)
	}
	return t.planInstall(e, dir)
}

func (t target) planInstall(e Env, dir string) ([]*edit, error) {
	if t.apart != nil {
		if err := t.apart(e, dir); err != nil {
			return nil, err
		}
	}
	files, err := t.planFiles(e, dir, false)
	if err != nil {
		return nil, err
	}
	settings, err := t.planSettings(e, dir, files[0].path, false)
	if err != nil {
		return nil, err
	}
	// Settings never name a file that is not there.
	return append(files, settings...), nil
}

func (t target) planRemoval(e Env, dir string) ([]*edit, error) {
	files, err := t.planFiles(e, dir, true)
	if err != nil {
		return nil, err
	}
	// Someone else's plugin of the same name stays switched on.
	var settings []*edit
	if foreign := t.plugin != nil && files[0].exists && !files[0].remove; !foreign {
		if settings, err = t.planSettings(e, dir, files[0].path, true); err != nil {
			return nil, err
		}
	}
	if files[0].remove && filepath.Ext(files[0].path) == ".py" {
		cache, err := removeCache(files[0])
		if err != nil {
			return nil, err
		}
		folder := filepath.Dir(files[0].path)
		files[len(files)-1].prune = []string{filepath.Join(folder, "__pycache__"), folder}
		files = append(cache, files...)
	}
	return append(settings, files...), nil
}

func (t target) planFiles(e Env, dir string, remove bool) ([]*edit, error) {
	var files []*edit
	for _, o := range t.own(e, dir) {
		f, err := t.planOwn(o, remove)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

func (t target) planSettings(e Env, dir, script string, remove bool) ([]*edit, error) {
	if t.settings == nil {
		return nil, nil
	}
	command := ""
	if t.plugin == nil {
		build := t.command
		if build == nil {
			build = hookCommand
		}
		command = build(e.GOOS, script)
	}
	return t.settings(e, dir, command, remove)
}

func (t target) planOwn(o ownFile, remove bool) (*edit, error) {
	f, err := readScript(o.path)
	if err != nil {
		return nil, err
	}
	if f.exists && !ownScript(f.old, t.id) {
		if !remove {
			return nil, fmt.Errorf("%s: not installed by qcrew, move it away first", f.path)
		}
		return f, nil // left alone
	}
	switch {
	case remove:
		f.remove = f.exists
		if o.prune {
			f.prune = []string{filepath.Dir(f.path)}
		}
	default:
		if f.data, err = o.asset(); err != nil {
			return nil, err
		}
	}
	return f, nil
}
