package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// teller imitates the system, so that a test never shows or plays anything.
type teller struct {
	out             notify.Outcome
	notified, sound []string
}

func (t *teller) answer() <-chan notify.Outcome {
	ch := make(chan notify.Outcome, 1)
	ch <- t.out
	return ch
}

func (t *teller) Notify(pane, title, body string) <-chan notify.Outcome {
	t.notified = append(t.notified, title+" | "+body)
	return t.answer()
}

func (t *teller) Sound(k notify.Kind, custom string) <-chan notify.Outcome {
	t.sound = append(t.sound, k.State()+" "+custom)
	return t.answer()
}

func (t *teller) Close() {}

// telling starts a client with two tabs, the second of which does not show,
// and returns the pane in it.
func telling(t *testing.T, set *config.Notify, sys *teller) (*fixture, state.ID) {
	t.Helper()
	var hidden state.ID
	f := start(t, wide, 16, func(s *state.Session) {
		sp, _ := s.FindSpace(s.NewSpace("work", ""))
		tab, err := s.NewTab(sp.ID, "", "")
		if err != nil {
			t.Fatal(err)
		}
		_, second, _ := s.FindTab(tab)
		hidden = second.Pane.ID
	})
	f.model.side.Alerts = &Alerts{
		Settings: func() config.Notify { return *set }, System: sys,
		Env: func(k string) string { return map[string]string{"TERM": "xterm-kitty"}[k] },
	}
	f.reports(hidden, api.AgentWorking)
	f.later(time.Second)
	return f, hidden
}

func (f *fixture) reports(pane state.ID, status string) {
	f.server.Describe(api.Pane{ID: pane, Status: api.StatusRunning, Agent: "claude", AgentStatus: status})
	f.settle()
}

func (f *fixture) later(d time.Duration) {
	f.clock.t = f.clock.t.Add(d)
	f.send(alertTick{})
}

func (f *fixture) toast() string {
	_, lines := f.model.toastBox(f.model.layout().panes)
	return strings.Join(f.bare(lines), " | ")
}

// bare are the lines of the toast without the icon before them.
func (f *fixture) bare(lines []string) []string {
	if len(lines) == 0 {
		return nil
	}
	t, _ := f.model.alerts.toasts.Shown()
	lead := f.model.iconStyles().Icon(toastLevel(t).Icon()) + " "
	out := []string{strings.TrimPrefix(lines[0], lead)}
	for _, line := range lines[1:] {
		out = append(out, strings.TrimPrefix(line, strings.Repeat(" ", f.model.method.StringWidth(lead))))
	}
	return out
}

func TestToastLeadsToThePane(t *testing.T) {
	f, hidden := telling(t, &config.Notify{Delivery: config.DeliveryCrew, DelaySeconds: 1}, &teller{})
	f.reports(hidden, api.AgentBlocked)
	f.later(500 * time.Millisecond)
	f.reports(hidden, api.AgentWorking)
	f.later(time.Second)
	if got := f.toast(); got != "" {
		t.Fatalf("a short change shows %q", got)
	}
	f.reports(hidden, api.AgentBlocked)
	room := f.model.room
	f.later(time.Second)
	if got := f.toast(); got != "claude needs attention | work · 2" || f.model.room != room {
		t.Fatalf("shows %q", got)
	}
	f.server.Requests()
	r, _ := f.model.toastBox(f.model.layout().panes)
	f.click(r.X-left+1, r.Y-1)
	f.settle()
	if got := strings.Join(f.requests(), "\n"); !strings.Contains(got, api.MethodPaneFocus) || f.toast() != "" {
		t.Errorf("after the click: %q, %q", got, f.toast())
	}
}

func TestToastEndsByItself(t *testing.T) {
	f, hidden := telling(t, &config.Notify{Delivery: config.DeliveryCrew, DelaySeconds: 1}, &teller{})
	f.reports(hidden, api.AgentDone)
	f.later(time.Second)
	if f.toast() == "" {
		t.Fatal("nothing shows")
	}
	f.later(5 * time.Second)
	if got := f.toast(); got != "" {
		t.Errorf("still shows %q", got)
	}
}

func TestNothingAboutTheVisibleTab(t *testing.T) {
	set := &config.Notify{Delivery: config.DeliverySystem, Sound: true, DelaySeconds: 1}
	sys := &teller{}
	f, _ := telling(t, set, sys)
	shown := f.paneIDs()[0]
	f.reports(shown, api.AgentWorking)
	f.later(time.Second)
	f.reports(shown, api.AgentDone)
	f.later(time.Second)
	if len(sys.notified)+len(sys.sound) != 0 {
		t.Fatalf("told %q %q", sys.notified, sys.sound)
	}
	f.send(tea.BlurMsg{})
	f.reports(shown, api.AgentWorking)
	f.later(time.Second)
	f.reports(shown, api.AgentDone)
	f.later(time.Second)
	if len(sys.notified) != 1 || len(sys.sound) != 1 {
		t.Errorf("told %q %q without the focus", sys.notified, sys.sound)
	}
}

// TestNothingAboutTheVisibleMirror of an agent whose own tab is in another space.
func TestNothingAboutTheVisibleMirror(t *testing.T) {
	f, hidden := telling(t, &config.Notify{Delivery: config.DeliveryCrew, DelaySeconds: 1}, &teller{})
	var other state.ID
	f.server.Change(func(s *state.Session) { other = s.NewSpace("other", "") })
	f.settle()
	f.model.openEntry(other)
	f.settle()
	f.model.agentMenu(hidden, 1, 1)
	f.choose("Open beside")
	f.settle()
	if f.client.Focused() != hidden {
		t.Fatal("no mirror")
	}
	f.reports(hidden, api.AgentBlocked)
	f.later(time.Second)
	if got := f.toast(); got != "" {
		t.Errorf("shows %q", got)
	}
}

func TestMissingToolsAreSaidOnce(t *testing.T) {
	set := &config.Notify{Delivery: config.DeliverySystem, Sound: true, DelaySeconds: 1}
	sys := &teller{out: notify.Outcome{Missing: true, NoPlayer: true}}
	f, hidden := telling(t, set, sys)
	seen := map[string]int{}
	for range 2 {
		f.reports(hidden, api.AgentBlocked)
		f.later(time.Second)
		for f.toast() != "" {
			seen[f.toast()]++
			f.later(10 * time.Second)
		}
		f.reports(hidden, api.AgentWorking)
		f.later(time.Second)
	}
	want := map[string]int{
		"claude needs attention | work · 2":                                                    2,
		"No system notification is possible here. | qcrew shows notifications itself instead.": 1,
		"No program for sounds is installed. | qcrew rings the terminal bell instead.":         1,
	}
	for text, n := range want {
		if seen[text] != n {
			t.Errorf("%q shown %d times: %v", text, seen[text], seen)
		}
	}
	if f.bells != 2 {
		t.Errorf("%d bells", f.bells)
	}
}

func TestTerminalAndSoundPerAgent(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.wav")
	set := &config.Notify{
		Delivery: config.DeliveryTerminal, DelaySeconds: 1, Sound: true, SoundPath: file,
		SoundAgents: map[string]string{"claude": "off"},
	}
	sys := &teller{}
	f, hidden := telling(t, set, sys)
	f.reports(hidden, api.AgentBlocked)
	f.later(time.Second)
	if len(f.raws) != 1 || !strings.Contains(f.raws[0], "claude needs attention") || len(sys.sound) != 0 {
		t.Errorf("wrote %q, played %q", f.raws, sys.sound)
	}
	set.SoundAgents = nil
	f.reports(hidden, api.AgentDone)
	f.later(time.Second)
	if len(sys.sound) != 1 || sys.sound[0] != "finished "+file {
		t.Errorf("played %q", sys.sound)
	}
}

func TestToastDelayAndPosition(t *testing.T) {
	set := config.DefaultNotify()
	set.Delivery, set.DelaySeconds = config.DeliveryCrew, 5
	f, hidden := telling(t, &set, &teller{})
	f.later(4 * time.Second)
	f.reports(hidden, api.AgentBlocked)
	f.later(4 * time.Second)
	if got := f.toast(); got != "" {
		t.Fatalf("shows %q before the delay", got)
	}
	f.later(time.Second)
	area := f.model.layout().panes
	r, _ := f.model.toastBox(area)
	if r.X+r.Width != area.X+area.Width || r.Y+r.Height != area.Y+area.Height {
		t.Errorf("by default at %+v of %+v", r, area)
	}
	set.Position = config.TopLeft
	if r, _ = f.model.toastBox(area); r.X != area.X || r.Y != area.Y {
		t.Errorf("top left is %+v of %+v", r, area)
	}
	f.model.alerts.toasts.Close(f.model.now())
	f.model.alerts.toasts.Add(f.model.now(), notify.Toast{Title: "Built", Position: "bottom-right"})
	if r, _ = f.model.toastBox(area); r.X+r.Width != area.X+area.Width || r.Y+r.Height != area.Y+area.Height {
		t.Errorf("a message that names bottom right is at %+v of %+v", r, area)
	}
}
