package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// configStart starts a client whose settings file holds text, none without
// text, and whose server reads the same file.
func configStart(t *testing.T, width, narrow int, text string) *fixture {
	t.Helper()
	file := filepath.Join(t.TempDir(), "config.yaml")
	if text != "" {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	settings, _, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	problems := func() []config.Problem { _, p := settings.Reload(); return p }
	f := startSide(t, width, 20, &Sidebar{Narrow: func() int { return narrow }, Alerts: &Alerts{
		Settings: func() config.Notify { return settings.Config().Notify }, Problems: problems,
	}}, onePane)
	var server []string
	for _, p := range problems() {
		server = append(server, p.Error())
	}
	f.server.Problems(server...)
	f.model.checkConfig()
	f.settle()
	return f
}

const wrongSettings = "format: 1\nscrollback_lines: 1\nnonsense: true\n"

func TestSettingsProblemsAtStart(t *testing.T) {
	for name, c := range map[string]struct{ width, narrow int }{"problems": {100, 0}, "problems_narrow": {44, 64}} {
		t.Run(name, func(t *testing.T) {
			f := configStart(t, c.width, c.narrow, wrongSettings)
			// The same problems of server and client show once.
			if got := f.model.problems; len(got) != 3 || got[0] != "2 errors in the settings" ||
				!strings.HasPrefix(got[1], "config.yaml:2: ") || !strings.HasPrefix(got[2], "config.yaml:3: ") {
				t.Fatalf("problems %q", got)
			}
			f.snapshot(name)
			r, _ := f.model.noticeBox(f.model.layout().panes)
			f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: r.X + r.Width - 2, Y: r.Y},
				tea.MouseReleaseMsg{Button: tea.MouseLeft, X: r.X + r.Width - 2, Y: r.Y})
			if r, _ = f.model.noticeBox(f.model.layout().panes); r.Height > 0 {
				t.Error("stays after closing")
			}
		})
	}
}

func TestSettingsProblemsOfFiles(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want int
	}{"missing": {"", 0}, "broken": {"format: [\n", 2}, "partly wrong": {wrongSettings, 3}} {
		if got := configStart(t, 100, 0, c.text).model.problems; len(got) != c.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestProblemsAreCleanAndCut(t *testing.T) {
	f := start(t, wide, 24, onePane)
	f.server.Problems("config.yaml:2: \x1b[2Ja\u202e"+strings.Repeat("x", 1000), "other")
	f.model.checkConfig()
	f.settle()
	got := f.model.problems
	if len(got) != 3 || !strings.HasPrefix(got[1], "config.yaml:2: [2Jaxx") || f.model.method.StringWidth(got[1]) > maxReason {
		t.Errorf("problems %q", got)
	}
}

func TestReloadShowsProblemsOfBothFiles(t *testing.T) {
	f := configStart(t, 100, 0, wrongSettings)
	f.server.Problems("config.yaml:9: server only")
	f.press("ctrl+b", "shift+r")
	d, ok := f.model.pop.(*dialog)
	if !ok || len(d.lines) != 4 || d.lines[0] != "3 errors in the settings" || !slices.Contains(d.lines, "config.yaml:9: server only") {
		t.Fatalf("dialog = %+v", f.model.pop)
	}
}

func TestRefusedActionSaysWhy(t *testing.T) {
	f := start(t, wide, 25, onePane)
	var waits []time.Duration
	f.model.after = func(d time.Duration, _ func(time.Time) tea.Msg) tea.Cmd { waits = append(waits, d); return nil }
	f.server.Refuse(api.MethodStackSplit, api.CodeInvalid)
	f.send(keys("ctrl+b", "v")...)
	f.settle()
	if !strings.Contains(f.screen(), "Not possible: refused") || !slices.Contains(waits, 3*time.Second) {
		t.Errorf("waits %v, screen:\n%s", waits, f.screen())
	}
	f.send(copiedMsg{f.model.hint.n})
	if strings.Contains(f.screen(), "Not possible") {
		t.Error("stays")
	}
}

func TestGoneThingsSayNothing(t *testing.T) {
	f := start(t, wide, 25, onePane)
	f.server.Refuse(api.MethodStackSplit, api.CodeNotFound)
	f.send(keys("ctrl+b", "v")...)
	f.settle()
	if f.model.hint.shows || f.bells != 0 {
		t.Errorf("hint %+v, %d bells", f.model.hint, f.bells)
	}
}

func TestLongReasonWraps(t *testing.T) {
	f := start(t, left+30, 14, onePane)
	f.model.hintRefused("Not possible: " + strings.Repeat("a very long reason ", 8))
	f.snapshot("hint_refused")
}
