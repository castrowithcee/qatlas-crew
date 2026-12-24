package ui

import (
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const badPathText = "Path has control characters"

// frameChoice is a choice of an area's menu that the frame runs itself.
type frameChoice func(*Model)

// pathEntries are the menu entries about the path at: to copy it and, if the
// focused pane is on the same machine, to insert it there.
func (m *Model) pathEntries(at api.PathAt) []entry {
	out := []entry{m.copyPathEntry(at)}
	id := m.client.Focused()
	sp, _ := m.client.Tab()
	if id == "" || sp == nil || sp.Host != m.hostOf(at) {
		return out
	}
	into := m.client.Pane(id).Agent
	if into == "" {
		into = "shell"
	}
	return append(out, entry{"Insert path into " + clean(into, false), func(m *Model) {
		m.withPath(at, func(m *Model, path string) { m.insertPath(id, path) })
	}})
}

func (m *Model) copyPathEntry(at api.PathAt) entry {
	return entry{"Copy path", func(m *Model) { m.withPath(at, (*Model).copyPath) }}
}

// hostOf is the machine of what at names, empty for the local one.
func (m *Model) hostOf(at api.PathAt) string {
	sp := m.spaceByID(at.Space)
	if at.Pane != "" {
		sp, _ = m.paneByID(at.Pane)
	} else if sp == nil {
		sp, _ = m.groupByID(at.Space)
	}
	if sp == nil {
		return ""
	}
	return sp.Host
}

// withPath asks the server for the path and hands it on.
func (m *Model) withPath(at api.PathAt, then func(*Model, string)) {
	request(m, api.MethodPathOf, at, func(res api.FullPath, err error) {
		if err != nil {
			m.hintRefused("No path: " + reasonOf(err))
			return
		}
		then(m, res.Path)
	})
}

func (m *Model) copyPath(path string) {
	if !api.PlainPath(path) {
		m.hintRefused(badPathText)
		return
	}
	m.clip = path
	m.machine.setup.copied = copiedPath{text: path, path: true} // noteCopied adds from where
}

// insertPath pastes path into a pane, never with a line break.
func (m *Model) insertPath(id state.ID, path string) {
	if !api.PlainPath(path) {
		m.hintRefused(badPathText)
		return
	}
	m.toTerminal()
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
