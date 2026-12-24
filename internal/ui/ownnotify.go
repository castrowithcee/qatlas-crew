package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
)

// systemAnswerWait is how long a notification of the system may take to fail
// before it counts as shown. One that waits for a click stays for minutes.
const systemAnswerWait = 2 * time.Second

// ownNotice is a notification of a program that waits for its answer.
type ownNotice struct {
	from         *client.Client
	notification api.Notification
	toast        notify.Toast
	answered     bool
}

type (
	// ownTold is the end of the system notification of a program.
	ownTold struct {
		*ownNotice
		notify.Outcome
	}
	// ownWaited ends the wait for a failure of the system.
	ownWaited struct{ *ownNotice }
)

func (t ownTold) fire(m *Model) {
	switch {
	case !t.Missing:
		m.answerOwn(t.ownNotice, api.NotifyShown)
	case t.answered:
		m.showOwn(t.ownNotice) // too late to say anything but to show it
	default:
		m.answerOwn(t.ownNotice, m.showOwn(t.ownNotice))
	}
}

func (w ownWaited) fire(m *Model) { m.answerOwn(w.ownNotice, api.NotifyShown) }

func (m *Model) takeNotifications() {
	for _, n := range m.client.Notifications() {
		m.takeNotification(n)
	}
}

// takeNotification shows a notification of a program the way the settings say,
// whether or not its pane is on the screen. Its texts are untrusted.
func (m *Model) takeNotification(n api.Notification) {
	a := m.side.Alerts
	if a == nil || a.Settings().Delivery == config.DeliveryOff {
		m.client.AnswerNotification(n.ID, api.NotifyDisabled)
		return
	}
	o := &ownNotice{from: m.client.Client, notification: n, toast: notify.Toast{
		Title:    notify.Clean(n.Title, api.MaxNotifyTitle),
		Body:     notify.Clean(n.Body, api.MaxNotifyBody),
		Position: n.Position,
	}}
	switch a.Settings().Delivery {
	case config.DeliveryTerminal:
		if seq, ok := notify.Sequence(a.Env, o.toast.Title, o.toast.Body); ok {
			m.later = append(m.later, tea.Raw(seq))
			m.answerOwn(o, api.NotifyShown)
			return
		}
	case config.DeliverySystem:
		out := a.System.Notify("", o.toast.Title, o.toast.Body)
		m.later = append(m.later, func() tea.Msg { return ownTold{o, <-out} },
			m.after(systemAnswerWait, func(time.Time) tea.Msg { return ownWaited{o} }))
		return
	}
	m.answerOwn(o, m.showOwn(o))
}

// showOwn shows a notification in qcrew and says what became of it. It never
// takes the place of another one.
func (m *Model) showOwn(o *ownNotice) string {
	m.alerts.toasts.Expire(m.now())
	if _, busy := m.alerts.toasts.Shown(); busy {
		return api.NotifyBusy
	}
	m.alerts.toasts.Add(m.now(), o.toast)
	if r, _ := m.toastBox(m.layout().panes); r.Height == 0 {
		m.alerts.toasts.Close(m.now())
		return api.NotifyNoClient // no room to show it
	}
	m.tellDue()
	m.relayout()
	return api.NotifyShown
}

// answerOwn answers once, and plays the sound of what is shown.
func (m *Model) answerOwn(o *ownNotice, reason string) {
	if o.answered {
		return
	}
	o.answered = true
	o.from.AnswerNotification(o.notification.ID, reason)
	a, sound := m.side.Alerts, o.notification.Sound
	if reason != api.NotifyShown || sound == "" || sound == api.SoundNone {
		return
	}
	set, kind := a.Settings(), notify.Finished
	if sound == api.SoundRequest {
		kind = notify.Blocked
	}
	if set.SoundFor("") {
		out := a.System.Sound(kind, soundFile(set, kind, a.Dir, a.Env))
		m.later = append(m.later, func() tea.Msg { return sounded{<-out} })
	}
}
