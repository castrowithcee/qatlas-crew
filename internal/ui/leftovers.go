package ui

import (
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/doctor"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	leftoversTitle = "Leftover processes"
	leftoversHigh  = 24
)

// leftoverList is what the window of the leftover processes shows.
type leftoverList struct {
	window *searchList
	list   []api.Leftover
	read   bool
	busy   string // what is under way, "" for nothing
	said   string // how the last ending went
	fail   string // why the list cannot be read
}

// showLeftovers opens the list of the processes that terminals left behind.
func (m *Model) showLeftovers() {
	w := &leftoverList{}
	title := leftoversTitle
	if m.side.Host != "" {
		name := clean(m.side.Host, false)
		if one := m.machine.now; one.Name != "" {
			name = clean(one.Name, false)
		}
		title += " on " + name
	}
	can := func(id string) bool {
		return w.busy == "" && slices.ContainsFunc(w.list, func(one api.Leftover) bool { return rowID(one) == id })
	}
	w.window = &searchList{
		title: title, hint: "Search processes", height: leftoversHigh, pickOnly: true,
		below: []string{"Known services stay unless you end them one by one."},
		rows:  w.rows,
		buttons: []listButton{
			{key: "delete", label: "End", tip: "End the chosen process (delete)", manage: !m.narrow(),
				with: can,
				run: func(m *Model, _ *searchList, id string) {
					if can(id) {
						w.end(m, api.LeftoverEnd{IDs: []string{id}})
					}
				}},
			{key: "ctrl+e", label: "End all", tip: "End every process but known services (ctrl+e)", manage: !m.narrow(),
				with: func(string) bool { return w.endable() },
				run: func(m *Model, _ *searchList, _ string) {
					if w.endable() {
						w.end(m, api.LeftoverEnd{All: true})
					}
				}},
			{key: "esc", label: "Close", tip: "Close the list (esc)", main: true,
				run: func(m *Model, _ *searchList, _ string) { m.closePopup() }},
		},
	}
	m.show(w.window)
	w.load(m)
}

func (w *leftoverList) endable() bool {
	return w.busy == "" && slices.ContainsFunc(w.list, func(one api.Leftover) bool {
		return one.Service == ""
	})
}

// warn puts what went wrong below the list.
func (w *leftoverList) warn() {
	w.window.warnings = slices.DeleteFunc([]string{w.fail, w.said}, func(text string) bool { return text == "" })
}

func (w *leftoverList) load(m *Model) {
	w.busy = "Reading..."
	m.client.Call(api.MethodLeftoverList, nil, func(res json.RawMessage, err error) {
		var found api.Leftovers
		if err == nil {
			err = json.Unmarshal(res, &found)
		}
		w.busy, w.read, w.fail, w.list = "", true, "", found.Processes
		var e *proto.Error
		switch {
		case errors.As(err, &e) && e.Code == api.CodeUnknownMethod:
			w.fail = "The processes cannot be listed."
			m.tellOutdated(m.machine.now.ID, "Listing leftover processes")
		case err != nil:
			w.fail = "The processes cannot be read: " + clean(err.Error(), false)
		}
		w.warn()
		m.relayout()
	})
}

// end ends processes and reads the list again.
func (w *leftoverList) end(m *Model, p api.LeftoverEnd) {
	if tooOldToEnd(w.list) {
		m.tellCannotEnd()
		return
	}
	w.busy, w.said = "Ending...", ""
	w.warn()
	m.client.Call(api.MethodLeftoverEnd, p, func(res json.RawMessage, err error) {
		var done api.LeftoverEnded
		if err == nil {
			err = json.Unmarshal(res, &done)
		}
		var e *proto.Error
		switch {
		case errors.As(err, &e) && e.Code == api.CodeNotFound:
			w.said = "That process had already ended."
		case err != nil:
			w.said = "Not ended: " + clean(err.Error(), false)
		case len(done.Left) > 0:
			w.said = stillRunning(done.Left)
		}
		w.load(m)
		m.relayout()
	})
	m.relayout()
}

func stillRunning(left []api.Leftover) string {
	names := make([]string, len(left))
	for i, one := range left {
		names[i] = clean(one.Name, false)
	}
	return "Still running: " + strings.Join(names, ", ")
}

// rowID names a process in the list, also one of a server that gives it no id.
func rowID(one api.Leftover) string {
	return cmp.Or(one.ID, "pid-"+strconv.Itoa(one.PID))
}

func (w *leftoverList) rows(m *Model, words []string, _, width int) (out []listRow) {
	quiet := look.Current().Quiet
	note := func(text string, style uv.Style) {
		for _, line := range wrapped(m, text, max(width-1, 1)) {
			out = append(out, listRow{spans: []span{{" " + line, style}}})
		}
	}
	if w.busy != "" {
		note(w.busy, quiet)
	}
	if w.read && w.fail == "" && len(w.list) == 0 {
		note("No leftover processes.", quiet)
	}
	for _, one := range w.list {
		name, from := clean(one.Name, false), m.cameFrom(one)
		if !holdsAll(name+" "+from+" "+one.Service, words) {
			continue
		}
		mark := ""
		if one.Service != "" {
			mark = "  known service"
		}
		use := "cpu " + (time.Duration(one.CPUMS) * time.Millisecond).Round(time.Second).String()
		detail := strings.Join([]string{from, processAge(one.StartedMS, m.now()), use, doctor.SizeText(one.Memory)}, " · ")
		id := rowID(one)
		out = append(out, listRow{id: id, spans: []span{{" " + name, uv.Style{}}, {mark, look.Current().Accent}}})
		for _, line := range wrapped(m, detail, max(width-3, 1)) {
			out = append(out, listRow{id: id, tail: true, spans: []span{{"   " + line, quiet}}})
		}
	}
	return out
}

// cameFrom names the terminal a process came from, or the one that is gone.
func (m *Model) cameFrom(one api.Leftover) string {
	if !one.Closed {
		if sp, t := m.paneByID(one.Pane); t != nil {
			return clean(place(m.client.Client, sp, t), false)
		}
	}
	return "closed terminal " + clean(string(one.Pane), false)
}

// processAge is how long ago a process started, "age unknown" if the server cannot tell.
func processAge(startedMS int64, now time.Time) string {
	if startedMS == 0 {
		return "age unknown"
	}
	d := max(now.Sub(time.UnixMilli(startedMS)), 0)
	n := func(v time.Duration) string { return strconv.FormatInt(int64(v), 10) }
	switch {
	case d < time.Minute:
		return n(d/time.Second) + "s"
	case d < time.Hour:
		return n(d/time.Minute) + "m"
	case d < 24*time.Hour:
		return n(d/time.Hour) + "h " + n(d%time.Hour/time.Minute) + "m"
	}
	return n(d/(24*time.Hour)) + "d " + n(d%(24*time.Hour)/time.Hour) + "h"
}

// listsLeftovers reports that the report names processes which the list of this window shows: those
// of this session on this machine.
func (m *Model) listsLeftovers(r kit.Report) bool {
	if m.side.Host != "" {
		return false
	}
	return slices.ContainsFunc(r.Findings, func(f kit.Finding) bool {
		if f.Severity != kit.SeverityWarning || !strings.HasPrefix(f.ID, "leftovers.") {
			return false
		}
		return m.side.Sessions == nil || f.ID == doctor.LeftoversID(m.side.Sessions.Current)
	})
}
