package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
)

// sourceAt is a connected source of the person's own as a round finds it.
func sourceAt(state snippetsource.State, problem snippetsource.Kind, at time.Time) []syncStand {
	s := snippetsource.Source{Name: "mine", Own: true, State: state, Transferred: at}
	if problem != "" {
		s.State, s.Problem = snippetsource.StateFailed, &snippetsource.Problem{Kind: problem,
			Detail: "fatal: https://ann:invented@example.invalid/x.git"}
	}
	return standsOf([]snippetsource.Source{s}, nil)
}

func startSyncStatus(t *testing.T, width int) *fixture {
	t.Helper()
	f, _, _ := startStatus(t, width)
	f.model.side.SnippetsDir = t.TempDir()
	f.model.side.ConfigFile = filepath.Join(t.TempDir(), "config.yaml")
	f.stand(statusStands["dirty"])
	return f
}

func (f *fixture) toastTitle() string {
	shown, _ := f.model.alerts.toasts.Shown()
	return shown.Title + " " + shown.Body
}

func TestStatusLineSaysHowTheSnippetsStand(t *testing.T) {
	f := startSyncStatus(t, 100)
	f.mustHave(false, "status:sync")
	f.mustHave(true, "status:snippets")
	then := f.clock.now().Add(-3 * time.Minute)
	for name, c := range map[string]struct {
		stands      []syncStand
		sign, cause string
		toast       bool
	}{
		"ok": {sourceAt(snippetsource.StateUpToDate, "", then), "✓", "Synced 3 min ago.", false},
		"warning": {sourceAt("", snippetsource.ProblemUnreachable, then), "▲",
			"Your snippets: The server cannot be reached. Synced 3 min ago.", false},
		"failed": {sourceAt("", snippetsource.ProblemNoAccess, then), "⊗",
			"Your snippets: Access is missing. Synced 3 min ago.", true},
	} {
		t.Run(name, func(t *testing.T) {
			f := startSyncStatus(t, 100)
			f.model.takeStands(c.stands)
			f.model.relayout()
			if got := f.textOf("status:sync"); !strings.Contains(got, c.sign) {
				t.Errorf("sign %q, want %q", got, c.sign)
			}
			if _, got, _ := f.model.statusTip(statusSync); !strings.Contains(got, c.cause) || strings.Contains(got, "invented") {
				t.Errorf("tip %q, want %q", got, c.cause)
			}
			if got := f.toastTitle(); strings.Contains(got, "Snippet sync") != c.toast || strings.Contains(got, "invented") {
				t.Errorf("toast %q", got)
			}
			f.snapshot("status_sync_" + name)
			f.send(tea.WindowSizeMsg{Width: 100, Height: 40})
			f.on("status:sync")
			if page, ok := f.model.pop.(*settingsPage); !ok || !page.snippets() {
				t.Fatalf("open is %T", f.model.pop)
			}
			f.wantScreen(c.cause, "every 15 minutes.")
		})
	}
	f.on("status:snippets")
	if f.model.snippetList == nil {
		t.Errorf("open is %T", f.model.pop)
	}
}

func TestTheSameFailureIsToldOnce(t *testing.T) {
	f := startSyncStatus(t, 100)
	at := f.clock.now()
	failed := sourceAt("", snippetsource.ProblemNoAccess, at)
	told := func(stands []syncStand) bool {
		f.model.alerts.toasts.Close(f.clock.now())
		f.model.takeStands(stands)
		return strings.Contains(f.toastTitle(), "Access is missing.")
	}
	if !told(failed) || told(failed) {
		t.Error("not told once")
	}
	told(sourceAt("", snippetsource.ProblemUnreachable, at))
	if told(failed) {
		t.Error("told again after the network was gone")
	}
	told(sourceAt(snippetsource.StateUpToDate, "", at))
	if !told(failed) {
		t.Error("not told again after a success")
	}
}

func TestSnippetIconsGiveWayToTheBranch(t *testing.T) {
	f := startSyncStatus(t, 100)
	f.model.takeStands(sourceAt(snippetsource.StateUpToDate, "", f.clock.now()))
	shown := func(width int) (out []string) {
		for _, p := range f.model.statusParts(Rect{0, 0, width, 1}) {
			out = append(out, p.action)
		}
		return out
	}
	text := f.model.statusMousePart(false).at.Width + f.model.spansWidth(f.model.statusText().spans)
	for width, want := range map[int]string{text + 8: "mouse repo sync snippets", text + 5: "mouse repo sync", text + 2: "mouse repo"} {
		if got := strings.Join(shown(width), " "); got != want {
			t.Errorf("at %d: %q, want %q", width, got, want)
		}
	}
}

func TestConnectingShowsTheFirstSyncAsDone(t *testing.T) {
	f, _ := sourcesDevice(t, wide, 40)
	f.model.side.SnippetSync = true
	f.openSources()
	f.lacks("every 15 minutes.")
	f.press("up", "enter")
	f.send(tea.PasteMsg{Content: remoteRepo(t)})
	f.press("ctrl+s")
	f.wantScreen("Connected.", "Synced just now.")
}
