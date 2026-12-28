package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// notifyOwn sends a notification and returns what the client answered.
func (f *fixture) notifyOwn(id uint64, n api.NotificationShow) (reason string) {
	f.t.Helper()
	f.server.Notification(api.Notification{ID: id, NotificationShow: n})
	want := fmt.Sprintf(`{"id":%d,"reason":"`, id)
	testutil.WaitFor(f.t, deadline, "the answer", func() bool {
		f.send(wakeMsg{})
		for _, r := range f.server.Requests() {
			if rest, ok := strings.CutPrefix(r.Params, want); ok && r.Method == api.MethodNotificationAnswer {
				reason = strings.TrimSuffix(rest, `"}`)
				return true
			}
		}
		return false
	})
	return reason
}

func TestOwnNotificationInQcrew(t *testing.T) {
	set := &config.Notify{Delivery: config.DeliveryCrew, Sound: true}
	sys := &teller{}
	f, hidden := telling(t, set, sys)
	message := api.NotificationShow{Title: "build\x1b[31m failed\u202e", Body: "api: here", Sound: api.SoundDone}
	if got := f.notifyOwn(1, message); got != api.NotifyShown {
		t.Fatal(got)
	}
	panes := f.model.layout().panes
	r, lines := f.model.toastBox(panes)
	if len(lines) != 2 || strings.ContainsRune(lines[0], '\x1b') || f.bare(lines)[1] != "api: here" ||
		r.X+r.Width != panes.X+panes.Width || r.Y+r.Height != panes.Y+panes.Height {
		t.Errorf("shows %q at %+v", lines, r)
	}
	if len(sys.sound) != 1 || !strings.HasPrefix(sys.sound[0], "finished") {
		t.Errorf("played %q", sys.sound)
	}
	if got := f.notifyOwn(2, message); got != api.NotifyBusy {
		t.Errorf("while another shows: %s", got)
	}
	// What agents have to say waits its turn.
	f.reports(hidden, api.AgentBlocked)
	f.later(time.Second)
	f.later(10 * time.Second)
	if got := f.toast(); !strings.HasPrefix(got, "claude needs attention") {
		t.Errorf("after it: %q", got)
	}
	f.later(10 * time.Second)

	set.Sound = false
	for at, want := range map[string][2]bool{ // left, top
		api.NotifyTopLeft: {true, true}, api.NotifyTopRight: {false, true}, api.NotifyBottomLeft: {true, false},
	} {
		if got := f.notifyOwn(3, api.NotificationShow{Title: "x", Position: at}); got != api.NotifyShown {
			t.Fatal(at, got)
		}
		r, _ := f.model.toastBox(f.model.layout().panes)
		if got := [2]bool{r.X == panes.X, r.Y == panes.Y}; got != want {
			t.Errorf("%s at %+v", at, r)
		}
		f.later(time.Minute)
	}
	if len(sys.sound) != 2 { // the agent's, none with sounds off
		t.Errorf("played %q", sys.sound)
	}
}

func TestOwnNotificationByTheSettings(t *testing.T) {
	set := &config.Notify{Delivery: config.DeliveryOff, Sound: true}
	sys := &teller{}
	f, _ := telling(t, set, sys)
	message := api.NotificationShow{Title: "done", Body: "all", Sound: api.SoundRequest}
	if got := f.notifyOwn(1, message); got != api.NotifyDisabled || f.toast() != "" || len(sys.sound) != 0 {
		t.Errorf("off: %s, %q, %q", got, f.toast(), sys.sound)
	}
	set.Delivery = config.DeliveryTerminal
	if got := f.notifyOwn(2, message); got != api.NotifyShown || len(f.raws) != 1 ||
		!strings.Contains(f.raws[0], "done") || f.toast() != "" {
		t.Errorf("terminal: %s, %q, %q", got, f.raws, f.toast())
	}
	set.Delivery = config.DeliverySystem
	if got := f.notifyOwn(3, message); got != api.NotifyShown || len(sys.notified) != 1 ||
		sys.notified[0] != "done | all" || f.toast() != "" {
		t.Errorf("system: %s, %q, %q", got, sys.notified, f.toast())
	}
	sys.out = notify.Outcome{Missing: true}
	if got := f.notifyOwn(4, message); got != api.NotifyShown || f.toast() != "done | all" {
		t.Errorf("without a tool: %s, %q", got, f.toast())
	}
	f.model.side.Alerts = nil
	if got := f.notifyOwn(5, message); got != api.NotifyDisabled {
		t.Errorf("without alerts: %s", got)
	}
}
