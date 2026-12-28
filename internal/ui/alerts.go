package ui

import (
	"cmp"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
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
	queues    map[string]*notify.Queue // by machine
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
		m.openKey(t.toast.Pane)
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
		m.alerts.toasts.Add(m.now(), notify.Toast{Level: notify.Warning, Title: "No program for sounds is installed.",
			Body: "qcrew rings the terminal bell instead."})
		m.tellDue()
	}
}

// fallBack shows in qcrew what another way could not, and says so once.
func (m *Model) fallBack(t notify.Toast, why string) {
	m.alerts.toasts.Add(m.now(), t)
	if !m.alerts.saidNotify {
		m.alerts.saidNotify = true
		m.alerts.toasts.Add(m.now(), notify.Toast{Level: notify.Warning, Title: why, Body: "qcrew shows notifications itself instead."})
	}
}

// watchAlerts takes in the status of the agents.
func (m *Model) watchAlerts() {
	if m.side.Alerts == nil {
		return
	}
	delay := time.Duration(m.side.Alerts.Settings().DelaySeconds) * time.Second
	queues := map[string]*notify.Queue{}
	for _, one := range m.machines() {
		if one.Client == nil {
			continue
		}
		status := map[string]string{}
		for _, sp := range one.Client.Spaces() {
			for _, t := range sp.Tabs {
				status[string(t.Pane.ID)] = one.Client.Pane(t.Pane.ID).AgentStatus
			}
		}
		q := m.alerts.queues[one.ID]
		if q == nil {
			q = &notify.Queue{}
		}
		q.Observe(m.now(), delay, status)
		queues[one.ID] = q
	}
	m.alerts.queues = queues
	m.tellDue()
}

// tellDue tells what has lasted, ends the toast whose time is over and waits
// for the next of both.
func (m *Model) tellDue() {
	now := m.now()
	before, shown := m.alerts.toasts.Shown()
	next := m.tellLasting(now)
	m.alerts.toasts.Expire(now)
	if after, still := m.alerts.toasts.Shown(); after != before || still != shown {
		m.relayout()
	}
	if end := m.alerts.toasts.Next(); next.IsZero() || !end.IsZero() && end.Before(next) {
		next = end
	}
	if at := m.alerts.tickAt; !next.IsZero() && (at.IsZero() || next.Before(at) || !at.After(now)) {
		m.alerts.tickAt = next
		m.later = append(m.later, m.after(next.Sub(now), func(time.Time) tea.Msg { return alertTick{} }))
	}
}

// tellLasting tells what has lasted on any machine and returns when there may be
// more, zero for never.
func (m *Model) tellLasting(now time.Time) (next time.Time) {
	for _, one := range m.machines() {
		q := m.alerts.queues[one.ID]
		if q == nil || one.Client == nil {
			continue
		}
		for _, c := range q.Due(now) {
			m.tell(one, c)
		}
		if at := q.Next(); next.IsZero() || !at.IsZero() && at.Before(next) {
			next = at
		}
	}
	return next
}

func (m *Model) tell(one machines.Machine, c notify.Change) {
	sp, tab := findPane(one.Client, state.ID(c.Pane))
	if sp == nil {
		return
	}
	_, current := m.client.Tab()
	a, pane := m.side.Alerts, one.Client.Pane(state.ID(c.Pane))
	set := a.Settings()
	effects := notify.Decide(one.ID == m.machine.now.ID && current != nil && current.Terminal() == tab.Pane.ID, m.alerts.unfocused)
	where, key := place(one.Client, sp, tab), c.Pane
	if one.ID != machines.Own {
		where, key = one.Name+" · "+where, one.ID+keySign+key
	}
	title, body := notify.Message(pane.Agent, where, c.Kind)
	toast := notify.Toast{Pane: key, Kind: c.Kind, Title: title, Body: body}
	m.alerts.toasts.Drop(m.now(), key) // what it said no longer holds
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
		out := a.System.Notify(key, title, body)
		m.later = append(m.later, func() tea.Msg { return told{<-out, toast} })
	}
	if effects.Sound && set.SoundFor(pane.Agent) {
		out := a.System.Sound(c.Kind, soundFile(set, c.Kind, a.Dir, a.Env))
		m.later = append(m.later, func() tea.Msg { return sounded{<-out} })
	}
}

// keySign stands between the machine and the pane in the key of a toast. Of
// this machine only the pane is there.
const keySign = "/"

// openKey goes to the pane of a toast.
func (m *Model) openKey(key string) {
	machine, pane, elsewhere := strings.Cut(key, keySign)
	if !elsewhere {
		machine, pane = machines.Own, key
	}
	m.showMachine(machine, destination{pane: state.ID(pane)})
}

// findPane returns nil for "", which is the pane of a tab without a terminal.
func findPane(c *client.Client, id state.ID) (*state.Space, *state.Tab) {
	for _, sp := range c.Spaces() {
		for _, t := range sp.Tabs {
			if t.Pane.ID == id && id != "" {
				return sp, t
			}
		}
	}
	return nil, nil
}

// place names the space of a pane, and its tab if the space has several.
func place(c *client.Client, sp *state.Space, t *state.Tab) string {
	if len(sp.Tabs) < 2 {
		return sp.Name
	}
	return sp.Name + " · " + TabName(c, sp, t)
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
	lead := m.iconStyles().Icon(toastLevel(t).Icon()) + " "
	lines := []string{lead + t.Title}
	if t.Body != "" && area.Height > 1 {
		lines = append(lines, strings.Repeat(" ", m.method.StringWidth(lead))+t.Body)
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

// toastLevel is the kind of message a toast is, which gives it its icon and color.
func toastLevel(t notify.Toast) look.Level {
	switch {
	case t.Level == notify.Failure:
		return look.LevelCritical
	case t.Level == notify.Warning, t.Kind == notify.Blocked:
		return look.LevelWarning
	case t.Kind == notify.Finished:
		return look.LevelSuccess
	}
	return look.LevelHint
}

// drawToast draws the toast, if there is one, and returns where it is.
func (m *Model) drawToast(c *canvas, area Rect) Rect {
	r, lines := m.toastBox(area)
	if len(lines) == 0 {
		return r
	}
	t, _ := m.alerts.toasts.Shown()
	level := toastLevel(t)
	for i, line := range lines {
		c.text(r.X, r.Y+i, r.Width, strings.Repeat(" ", r.Width), level.Banner())
		c.text(r.X+1, r.Y+i, r.Width-2, line, level.Banner())
	}
	m.markIcons(c, Rect{r.X, r.Y, r.Width, 1}, level.Icon())
	return r
}

// openToast closes the toast and goes to its pane.
func (m *Model) openToast() {
	t, ok := m.alerts.toasts.Shown()
	if !ok {
		return
	}
	m.alerts.toasts.Close(m.now())
	switch {
	case t.Leftovers:
		m.showMachine(t.Machine, destination{then: (*Model).showLeftovers})
	case t.Pane != "":
		m.openKey(t.Pane)
	}
	m.tellDue()
	m.relayout()
}
