package ui

import (
	"cmp"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/news"
)

const (
	// updateEvery is how long a client waits between two looks for a new version. Updates.Newer decides whether a
	// look reaches the release server.
	updateEvery = time.Hour

	noUpdate = "No update"
)

// Updates is how a client learns about new versions of qcrew and has one installed. The client of the user's
// machine gives it, because that is where the program is replaced.
type Updates struct {
	Running string
	// Newer returns a newer version, "" for none. It is quiet about failures and may answer from an earlier look.
	Newer func() string
	// Look asks the release server now.
	Look func() (latest string, newer bool, err error)
	// Installable explains why the program cannot replace itself, nil if it can.
	Installable func() error
	// Notes loads the news file of the release called version.
	Notes func(version string) (string, error)
	// Own is the news file of this program.
	Own string
	// Seen notes that the news of this program are seen, nil for showing none at the start. since is the version
	// the user had before, and due is true if this client is the one to show what is new since then.
	Seen func() (since string, due bool)
	// Chosen is the version the user wants, once the client has ended for it.
	Chosen string

	newer   string // as last found
	since   string // the version before this one, as Seen said
	looking bool   // the user waits for an answer
	// declines has the question about the update preselect refusing it, as it came from a message.
	declines bool
}

// updateSeen is the end of a look on its own.
type updateSeen struct{ version string }

// updateDue is the time of the next one.
type updateDue struct{}

// updateLooked is the answer to a look the user asked for.
type updateLooked struct {
	latest, notes string
	newer         bool
	err, blocked  error
}

func (s *Sidebar) newVersion() string {
	if s.Updates == nil {
		return ""
	}
	return clean(s.Updates.newer, false)
}

// quietLook looks in the background.
func (m *Model) quietLook() tea.Cmd {
	u := m.side.Updates
	if u == nil || u.Newer == nil {
		return nil
	}
	return func() tea.Msg { return updateSeen{u.Newer()} }
}

func (s updateSeen) fire(m *Model) {
	m.side.Updates.newer = s.version
	m.relayout()
	m.later = append(m.later, m.after(updateEvery, func(time.Time) tea.Msg { return updateDue{} }))
}

func (updateDue) fire(m *Model) { m.later = append(m.later, m.quietLook()) }

// update looks for a new version and then asks whether to install it.
func (m *Model) update() {
	u := m.side.Updates
	if u == nil || u.Look == nil {
		m.tellUpdate(noUpdate, "This qcrew cannot look for new versions.")
		return
	}
	if u.looking {
		return
	}
	u.looking = true
	m.later = append(m.later, func() tea.Msg {
		out := updateLooked{}
		out.latest, out.newer, out.err = u.Look()
		if out.err == nil && out.newer {
			out.blocked = u.Installable()
		}
		if out.err == nil && out.newer && out.blocked == nil && u.Notes != nil {
			out.notes, _ = u.Notes(out.latest) // the update works without them
		}
		return out
	})
}

func (l updateLooked) fire(m *Model) {
	u := m.side.Updates
	declines := u.declines
	u.looking, u.declines = false, false
	latest := clean(l.latest, false)
	if l.err == nil {
		u.newer = ""
		if l.newer {
			u.newer = l.latest
		}
		m.relayout()
	}
	switch {
	case l.err != nil:
		m.tellUpdate(noUpdate, clean(l.err.Error(), false))
	case !l.newer:
		lines := []string{"This is " + u.Running + ", there is no newer version."}
		if declines {
			lines = append(lines, "The other side has a newer one: see update_channel in the settings, or update qcrew "+
				"here the way you installed it.")
		}
		m.tellUpdate(noUpdate, lines...)
	case l.blocked != nil:
		m.tellUpdate(noUpdate, "Version "+latest+" is available, this is "+u.Running+".",
			clean(cmp.Or(l.blocked.Error(), "It cannot be installed."), false))
	default:
		m.askUpdate(l.latest, l.notes, declines)
	}
}

func (m *Model) tellUpdate(title string, lines ...string) {
	m.show(&dialog{title: title, lines: lines})
}

// askUpdate shows what is new in version and asks before the client detaches to install it. notes is the news
// file of that release, "" if it could not be loaded. Unsaved work is treated as when detaching.
func (m *Model) askUpdate(version, notes string, declines bool) {
	u := m.side.Updates
	lines := newsLines(news.Between(news.Parse(notes), u.Running, version))
	if len(lines) == 0 {
		lines = []string{"What is new in this version could not be loaded."}
	}
	d := newsWindow(shortVersion(version)+", you have "+shortVersion(u.Running), lines)
	d.note, d.buttons = "Your programs keep running during the update.", []string{"Update now", "Later"}
	d.accept = func(m *Model) {
		m.detach()
		u.Chosen = version // detach forgets an earlier choice
	}
	if declines {
		d.at = 1
	}
	m.show(d)
}

// updateEntries are the lines of the menu about versions, if this client knows of them: the update that waits, or
// a look for one and what is new.
func (m *Model) updateEntries() []entry {
	label := m.side.updateLabel()
	if label == "" {
		return nil
	}
	update := entry{label: label, run: (*Model).update, key: m.boundKey("update", 0), as: "Update qcrew"}
	if m.side.newVersion() != "" {
		return []entry{update}
	}
	return []entry{update, {label: whatsNew, run: (*Model).showOwnNews}}
}

func (s *Sidebar) updateLabel() string {
	switch v := s.newVersion(); {
	case s.Updates == nil:
		return ""
	case v != "":
		return "Update to " + shortVersion(v) + "..."
	}
	return "Check for updates..."
}
