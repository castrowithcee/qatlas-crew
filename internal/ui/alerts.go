package ui

import (
	"cmp"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Alerts is what a client needs to tell about agents that wait or have
// finished. Without it, it tells nothing.
type Alerts struct {
	Settings func() config.Notify
	Reload   func() // reads the settings file again
	// Problems is what is wrong in the settings file of this machine.
	Problems func() []config.Problem
	Dir      string // of the settings file, for relative sound files
	Env      func(string) string
	System   Teller
}

// Teller reaches the system of this machine, as *notify.System does.
type Teller interface {
	Notify(pane, title, body string) <-chan notify.Outcome
	Sound(k notify.Kind, custom string) <-chan notify.Outcome
	Close()
}

type alertState struct {
	queue     notify.Queue
	toasts    notify.Toasts
	unfocused bool // the terminal said that it lost the focus
	tickAt    time.Time

	saidNotify, saidSound bool
}

type (
	alertTick struct{}
	// told is the end of a notification, with what to show if it did not work.
	told struct {
		notify.Outcome
		toast notify.Toast
	}
	// sounded is the end of a sound.
	sounded struct{ notify.Outcome }
)

func (alertTick) fire(m *Model) { m.alerts.tickAt = time.Time{}; m.tellDue() }

func (t told) fire(m *Model) {
	if t.Clicked {
		m.focusPane(state.ID(t.toast.Pane))
	}
	if t.Missing {
		m.fallBack(t.toast, "No system notification is possible here.")
	}
	m.tellDue()
}

func (s sounded) fire(m *Model) {
	if !s.Missing {
		return
	}
	m.bell = true
	if s.NoPlayer && !m.alerts.saidSound {
		m.alerts.saidSound = true
		m.alerts.toasts.Add(m.now(), notify.Toast{Title: "No program for sounds is installed.",
			Body: "qcrew rings the terminal bell instead."})
		m.tellDue()
	}
}

// fallBack shows in qcrew what another way could not, and says so once.
func (m *Model) fallBack(t notify.Toast, why string) {
	m.alerts.toasts.Add(m.now(), t)
	if !m.alerts.saidNotify {
		m.alerts.saidNotify = true
		m.alerts.toasts.Add(m.now(), notify.Toast{Title: why, Body: "qcrew shows notifications itself instead."})
	}
}

// watchAlerts takes in the status of the agents.
func (m *Model) watchAlerts() {
	if m.side.Alerts == nil {
		return
	}
	status := map[string]string{}
	for _, sp := range m.client.Spaces() {
		for _, t := range sp.Tabs {
			for _, id := range t.PaneIDs() {
				status[string(id)] = m.client.Pane(id).AgentStatus
			}
		}
	}
	delay := time.Duration(m.side.Alerts.Settings().DelaySeconds) * time.Second
	m.alerts.queue.Observe(m.now(), delay, status)
	m.tellDue()
}

// tellDue tells what has lasted, ends the toast whose time is over and waits
// for the next of both.
func (m *Model) tellDue() {
	now := m.now()
	before, shown := m.alerts.toasts.Shown()
	for _, c := range m.alerts.queue.Due(now) {
		m.tell(c)
	}
	m.alerts.toasts.Expire(now)
	if after, still := m.alerts.toasts.Shown(); after != before || still != shown {
		m.relayout()
	}
	next := m.alerts.queue.Next()
	if end := m.alerts.toasts.Next(); next.IsZero() || !end.IsZero() && end.Before(next) {
		next = end
	}
	if at := m.alerts.tickAt; !next.IsZero() && (at.IsZero() || next.Before(at) || !at.After(now)) {
		m.alerts.tickAt = next
		m.later = append(m.later, m.after(next.Sub(now), func(time.Time) tea.Msg { return alertTick{} }))
	}
}

func (m *Model) tell(c notify.Change) {
	sp, tab := m.findPane(state.ID(c.Pane))
	if sp == nil {
		return
	}
	_, current := m.client.Tab()
	a, pane := m.side.Alerts, m.client.Pane(state.ID(c.Pane))
	set := a.Settings()
	effects := notify.Decide(current != nil && current.ID == tab.ID, m.alerts.unfocused)
	title, body := notify.Message(pane.Agent, place(sp, tab), c.Kind)
	toast := notify.Toast{Pane: c.Pane, Kind: c.Kind, Title: title, Body: body}
	m.alerts.toasts.Drop(m.now(), c.Pane) // what it said no longer holds
	switch {
	case set.Delivery == config.DeliveryCrew && effects.Toast:
		m.alerts.toasts.Add(m.now(), toast)
	case set.Delivery == config.DeliveryTerminal && effects.External:
		if seq, ok := notify.Sequence(a.Env, title, body); ok {
			m.later = append(m.later, tea.Raw(seq))
		} else {
			m.fallBack(toast, "This terminal is not known to show notifications.")
		}
	case set.Delivery == config.DeliverySystem && effects.External:
		out := a.System.Notify(c.Pane, title, body)
		m.later = append(m.later, func() tea.Msg { return told{<-out, toast} })
	}
	if effects.Sound && set.SoundFor(pane.Agent) {
		out := a.System.Sound(c.Kind, soundFile(set, c.Kind, a.Dir, a.Env))
		m.later = append(m.later, func() tea.Msg { return sounded{<-out} })
	}
}

func (m *Model) findPane(id state.ID) (*state.Space, *state.Tab) {
	for _, sp := range m.client.Spaces() {
		for _, t := range sp.Tabs {
			for _, p := range t.PaneIDs() {
				if p == id {
					return sp, t
				}
			}
		}
	}
	return nil, nil
}

// place names the space of a pane, and its tab if the space has several.
func place(sp *state.Space, t *state.Tab) string {
	if len(sp.Tabs) < 2 {
		return sp.Name
	}
	return sp.Name + " · " + TabName(sp, t)
}

// soundFile is the own sound file for k, empty for that of the system.
func soundFile(set config.Notify, k notify.Kind, dir string, env func(string) string) string {
	path := set.SoundDonePath
	if k == notify.Blocked {
		path = set.SoundRequestPath
	}
	if path == "" {
		path = set.SoundPath
	}
	if rest, home := strings.CutPrefix(path, "~/"); home {
		path, dir = rest, cmp.Or(env("HOME"), env("USERPROFILE"))
	}
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

// toastBox returns where the toast shows, and its lines: in the corner it
// names or the one of the settings, so that nothing has to move for it. The
// narrow view leaves out the settings and has the lower right. The toast moves
// past the notice and the badge of a mode.
func (m *Model) toastBox(area Rect) (Rect, []string) {
	t, ok := m.alerts.toasts.Shown()
	room := area.Width - 2
	if !ok || room < 1 || area.Height < 1 {
		return Rect{}, nil
	}
	lines := []string{t.Title}
	if t.Body != "" && area.Height > 1 {
		lines = append(lines, t.Body)
	}
	width := 0
	for i, line := range lines {
		lines[i] = m.method.Truncate(clean(line, false), room, "…")
		width = max(width, m.method.StringWidth(lines[i]))
	}
	width += 2
	at := config.Position(t.Position)
	if at == "" && !m.narrow() && m.side.Alerts != nil {
		at = m.side.Alerts.Settings().Position
	}
	at = cmp.Or(at, config.BottomRight)
	r := Rect{area.X, area.Y, width, len(lines)}
	if strings.HasSuffix(string(at), "right") {
		r.X += area.Width - width
	}
	top := strings.HasPrefix(string(at), "top")
	if !top {
		r.Y += area.Height - r.Height
	}
	notice, _ := m.noticeBox(area)
	mode, _ := m.modeBox(area)
	if r = pastSaid(r, top, []Rect{notice, mode}); r.Y < area.Y || r.Y+r.Height > area.Y+area.Height {
		return Rect{}, nil
	}
	return r, lines
}

// drawToast draws the toast, if there is one, and returns where it is.
func (m *Model) drawToast(c *canvas, area Rect) Rect {
	r, lines := m.toastBox(area)
	for i, line := range lines {
		c.text(r.X, r.Y+i, r.Width, strings.Repeat(" ", r.Width), look.Current().Toast)
		c.text(r.X+1, r.Y+i, r.Width-2, line, look.Current().Toast)
	}
	return r
}

// openToast closes the toast and goes to its pane.
func (m *Model) openToast() {
	t, ok := m.alerts.toasts.Shown()
	if !ok {
		return
	}
	m.alerts.toasts.Close(m.now())
	if t.Pane != "" {
		m.focusPane(state.ID(t.Pane))
	}
	m.tellDue()
	m.relayout()
}
