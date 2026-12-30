package ui

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const badPathText = "Path has control characters"

// frameChoice is a choice of an area's menu that the frame runs itself.
type frameChoice func(*Model)

// pathEntries are the menu entries about the path at: to copy it and, if the
// terminal used last is on the same machine, to insert it there.
func (m *Model) pathEntries(at api.PathAt) []entry {
	out := []entry{m.copyPathEntry(at)}
	id := m.terminal()
	sp, _ := m.client.Tab()
	if id == "" || sp == nil || sp.Host != m.hostOf(at) {
		return out
	}
	into := m.client.Pane(id).Agent
	if into == "" {
		into = "shell"
	}
	return append(out, entry{label: "Insert path into " + clean(into, false), run: func(m *Model) {
		m.withPath(at, func(m *Model, path string) { m.insertPath(id, path) })
	}, as: "Insert path"})
}

func (m *Model) copyPathEntry(at api.PathAt) entry {
	from := m.machine.now
	return entry{label: "Copy path", run: func(m *Model) {
		m.withPath(at, func(m *Model, path string) { m.copyPath(from, path) })
	}}
}

// hostOf is the machine of what at names, empty for the local one.
func (m *Model) hostOf(at api.PathAt) string {
	sp := m.spaceByID(at.Space)
	if at.Pane != "" {
		sp, _ = m.paneByID(at.Pane)
	} else if sp == nil {
		if sp, _ = m.groupByID(at.Space); sp == nil {
			sp, _ = tabIn(m.client.Client, at.Space)
		}
	}
	if sp == nil {
		return ""
	}
	return sp.Host
}

// caller sends requests: the client of a machine, or the one that shows, whose answers count only while it does.
type caller interface {
	Call(method string, params any, done func(json.RawMessage, error))
}

// withPath asks the server for the path and hands it on.
func (m *Model) withPath(at api.PathAt, then func(*Model, string)) { m.withPathOn(m.client, at, then) }

func (m *Model) withPathOn(c caller, at api.PathAt, then func(*Model, string)) {
	c.Call(api.MethodPathOf, at, decoded(func(res api.FullPath, err error) {
		if err != nil {
			m.hintRefused("No path: " + reasonOf(err))
			return
		}
		then(m, res.Path)
	}))
}

// clipPath copies text, which is a path or several of the machine from.
func (m *Model) clipPath(from machines.Machine, text string) {
	m.clip = text
	m.machine.setup.copied = copiedPath{text: text, machine: from.ID, name: machineName(from), path: true, known: true}
}

func (m *Model) copyPath(from machines.Machine, path string) {
	if !api.PlainPath(path) {
		m.hintRefused(badPathText)
		return
	}
	m.clipPath(from, path)
}

// copyPaths asks c, the client of v, for the paths one after the other and copies them, one per line. done gets that
// text.
func (m *Model) copyPaths(v *machineView, c caller, at []api.FilesAt, got []string, done func(text string)) {
	if len(at) == 0 {
		return
	}
	m.withPathOn(c, api.PathAt{FilesAt: at[0]}, func(m *Model, path string) {
		switch {
		case !api.PlainPath(path):
			m.hintRefused(badPathText)
		case len(at) > 1:
			m.copyPaths(v, c, at[1:], append(got, path), done)
		default:
			text := strings.Join(append(got, path), "\n")
			m.clipPath(v.Machine, text)
			done(text)
		}
	})
}

// insertPath pastes path into a pane, never with a line break.
func (m *Model) insertPath(id state.ID, path string) {
	if !api.PlainPath(path) {
		m.hintRefused(badPathText)
		return
	}
	m.focusPane(id)
	m.client.Call(api.MethodPanePaste, api.PanePaste{Pane: id, Text: path, Path: true}, func(_ json.RawMessage, err error) {
		if err != nil {
			m.hintRefused("Not inserted: " + reasonOf(err))
			return
		}
		m.hintSay("Inserted " + path)
	})
}

// reasonOf is what the server says about a refusal.
func reasonOf(err error) string {
	var e *proto.Error
	if errors.As(err, &e) {
		return e.Message
	}
	return err.Error()
}
