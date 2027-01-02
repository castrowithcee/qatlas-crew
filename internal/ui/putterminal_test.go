package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestCommandText(t *testing.T) {
	for raw, want := range map[string]string{
		"make test":                 "make test",
		"  $ make test \n":          "make test",
		"make test\r\n":             "make test",
		"make test\r":               "make test",
		"\n\n make\ttest\n  \n":     "make test",
		"a\rb":                      "a\nb",
		"a\u2028b\u0085c":           "a\nb\nc",
		"x\x1b[201~\x03\x7f\u009bz": "x[201~z",
		"cat <<-E\n\tx\nE\n":        "cat <<-E\n\tx\nE",
		"\x1b\x00":                  "",
	} {
		if got := commandText(raw); got != want {
			t.Errorf("commandText(%q) = %q, want %q", raw, got, want)
		}
	}
}

// putScene is a space with three terminals of which the server takes text only in those in free.
type putScene struct {
	*fixture
	ids     []state.ID
	free    map[state.ID]bool
	noBlock bool // no shell takes pasted text as a block
	retry   *putRetry
}

func putting3(t *testing.T, setup func(*state.Session), lacks ...string) *putScene {
	t.Helper()
	return puttingOn(t, "", setup, lacks...)
}

// puttingOn is putting3 with a server that names its operating system.
func puttingOn(t *testing.T, os string, setup func(*state.Session), lacks ...string) *putScene {
	t.Helper()
	side := &Sidebar{Narrow: func() int { return 0 }}
	s := &putScene{fixture: startOn(t, os, wide, 24, side, setup, lacks...), free: map[state.ID]bool{}}
	s.ids = s.paneIDs()
	s.model.after = func(_ time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		if r, ok := fn(time.Time{}).(putRetry); ok {
			s.retry = &r
		}
		return nil
	}
	s.server.Answer(api.MethodPanePaste, func(raw json.RawMessage) (any, string) {
		var p api.PanePaste
		_ = json.Unmarshal(raw, &p)
		switch {
		case !s.free[p.Pane]:
			return nil, "no shell waits for a command in the terminal"
		case s.noBlock && strings.Contains(p.Text, "\n"):
			return nil, "the program takes no bracketed pastes"
		}
		return nil, ""
	})
	return s
}

// put selects text in the second terminal and chooses the entry of its menu.
func (s *putScene) putText(text string) {
	s.t.Helper()
	s.model.mark = marking{pane: s.ids[1], text: &text}
	s.rightClick("pane:" + string(s.ids[1]))
	s.requests()
	s.choose(putLabel)
	s.settle()
}

func (s *putScene) pasteOf(id state.ID, text string) string {
	b, err := json.Marshal(api.PanePaste{Pane: id, Text: text, NeedBracketed: true, NeedPrompt: true})
	if err != nil {
		s.t.Fatal(err)
	}
	return api.MethodPanePaste + " " + string(b)
}

// sent are the pastes and the requests that open or show a terminal.
func (s *putScene) sent() (out []string) {
	for _, r := range s.requests() {
		method, _, _ := strings.Cut(r, " ")
		switch method {
		case api.MethodPanePaste, api.MethodPaneKey, api.MethodPaneInput, api.MethodTabCreate, api.MethodPaneFocus:
			out = append(out, r)
		}
	}
	return out
}

func (s *putScene) wantPut(want ...string) {
	s.t.Helper()
	if got := s.sent(); !slices.Equal(got, want) {
		s.t.Errorf("sent\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func (s *putScene) focus(id state.ID) string { return fmt.Sprintf(`pane.focus {"id":%q}`, id) }

func (s *putScene) dirs(dirs ...string) {
	for i, d := range dirs {
		s.server.Describe(api.Pane{ID: s.ids[i], Status: api.StatusRunning, Dir: d})
	}
	s.settle()
	s.requests()
}

func TestPutMenuOnlyWithASelection(t *testing.T) {
	s := putting3(t, panes)
	s.rightClick("pane:" + string(s.ids[1]))
	if slices.Contains(s.entries(), putLabel) {
		t.Error("offered without a selection")
	}
	s.press("esc")
	text := "ls"
	s.model.mark = marking{pane: s.ids[1], text: &text}
	s.rightClick("pane:" + string(s.ids[1]))
	got := s.entries()
	if i := slices.Index(got, putLabel); i < 0 || got[i+1] != "Save as snippet" {
		t.Errorf("menu = %q", got)
	}
}

func TestPutInTheSourceIfItIsFree(t *testing.T) {
	s := putting3(t, panes)
	s.free[s.ids[1]], s.free[s.ids[0]] = true, true
	s.putText("$ make\n")
	s.wantPut(s.pasteOf(s.ids[1], "make"), s.focus(s.ids[1]))
	s.says("Put in, not sent")
}

func TestPutPrefersTheSameFolder(t *testing.T) {
	s := putting3(t, panes)
	s.dirs("/b", "/a", "/a")
	s.free[s.ids[0]], s.free[s.ids[2]] = true, true
	s.putText("make")
	s.wantPut(s.pasteOf(s.ids[1], "make"), s.pasteOf(s.ids[2], "make"), s.focus(s.ids[2]))
}

func TestPutNeverAsksAnAgentOrAnotherSpace(t *testing.T) {
	s := putting3(t, func(st *state.Session) {
		panes(st)
		st.NewSpace("two", "")
	})
	s.server.Describe(api.Pane{ID: s.ids[0], Status: api.StatusRunning, Agent: promptAgent})
	s.server.Describe(api.Pane{ID: s.ids[2], Status: api.StatusFailed})
	s.settle()
	other := s.client.Spaces()[1].Tabs[0].Pane.ID
	s.free[other], s.free[s.ids[0]], s.free[s.ids[2]] = true, true, true
	s.putText("make")
	got := s.sent()
	if len(got) != 2 || got[0] != s.pasteOf(s.ids[1], "make") || !strings.HasPrefix(got[1], api.MethodTabCreate) {
		t.Errorf("sent %q", got)
	}
}

// newTerminal is the pane a tab.create of the fake server has made.
func (s *putScene) newTerminal() state.ID {
	s.t.Helper()
	id := s.client.Focused()
	if slices.Contains(s.ids, id) {
		s.t.Fatal("no new terminal")
	}
	return id
}

func (s *putScene) again(after time.Duration) {
	s.t.Helper()
	if s.retry == nil {
		s.t.Fatal("does not wait")
	}
	r := *s.retry
	s.retry = nil
	s.clock.advance(after)
	s.send(r)
	s.settle()
}

func TestPutInANewTabOnceItsShellIsReady(t *testing.T) {
	s := putting3(t, panes)
	s.dirs("/b", "/a", "/c")
	s.putText("make\ntest")
	got := s.sent()
	want := []string{s.pasteOf(s.ids[1], "make\ntest"), s.pasteOf(s.ids[0], "make\ntest"), s.pasteOf(s.ids[2], "make\ntest")}
	if len(got) != 4 || !slices.Equal(got[:3], want) || !strings.Contains(got[3], `"focus":true`) || !strings.Contains(got[3], `"dir":"/a"`) {
		t.Fatalf("sent %q", got)
	}
	pane := s.newTerminal()
	s.again(putAgain) // nothing shows yet
	s.wantPut()
	s.server.Show(pane, clienttest.Screen(20, 5, "$ "))
	s.settle()
	s.again(putAgain)
	s.wantPut(s.pasteOf(pane, "make\ntest")) // the shell is not at its prompt yet
	s.free[pane] = true
	s.again(putAgain)
	s.wantPut(s.pasteOf(pane, "make\ntest"))
	s.says("Put in, not sent")
	if s.retry != nil {
		t.Error("still waits")
	}
}

func TestPutExplainsAShellWithoutBlocks(t *testing.T) {
	s := putting3(t, panes)
	s.noBlock = true
	for _, id := range s.ids {
		s.free[id] = true
	}
	s.putText("make\ntest")
	pane := s.newTerminal()
	s.free[pane] = true
	s.sent()
	s.again(putSettle)
	s.again(putPatience)
	if h := s.model.hint; !h.bad || !strings.Contains(h.text, "Not put in: ") {
		t.Errorf("says %q", h.text)
	}
	if s.retry != nil {
		t.Error("still waits")
	}
}

func TestPutNeedsAServerThatLooks(t *testing.T) {
	s := putting3(t, panes, proto.CapPasteAtPrompt)
	s.putText("make")
	s.wantPut()
}

func TestPutWhatTheProgramCopied(t *testing.T) {
	s := putting3(t, panes)
	s.free[s.ids[1]] = true
	board := "copied in a browser"
	s.model.texts.read = func() string { return board }
	s.server.Copy(s.ids[1], "make all")
	s.settle()
	choose := func() {
		s.rightClick("pane:" + string(s.ids[1]))
		s.requests()
		s.choose(putLabel)
		s.settle()
	}
	choose()
	s.wantPut()
	s.says("Something else was copied")
	board = "make all"
	choose()
	s.wantPut(s.pasteOf(s.ids[1], "make all"), s.focus(s.ids[1]))
}

func TestPutFromTheListOfActions(t *testing.T) {
	s := putting3(t, panes)
	focused := s.client.Focused()
	s.free[focused] = true
	s.press("ctrl+b")
	s.put("put in a")
	s.press("enter")
	s.says("Select text in a terminal first")
	s.server.Show(focused, clienttest.Screen(20, 5, "some output"))
	testutil.WaitFor(t, deadline, "the screen", func() bool {
		s.send(wakeMsg{})
		return s.client.Screen(focused) != nil
	})
	s.mark(focused)
	s.press("ctrl+b")
	s.put("put in a")
	s.press("enter")
	s.wantPut(s.pasteOf(focused, markedText))
}

func TestPutStaysOnItsMachine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFleet(t, "one")
		var asked []string
		text := "make"
		f.servers[""].Answer(api.MethodPanePaste, func(raw json.RawMessage) (any, string) {
			asked = append(asked, string(raw))
			return nil, ""
		})
		from := f.model.client.Focused()
		f.quiet()
		f.send(does(func(m *Model) {
			m.mark = marking{pane: from, text: &text}
			m.putInTerminal(from)
			m.showMachine(f.id("one"), destination{})
		}))
		f.settle()
		if len(asked) != 1 || !strings.Contains(asked[0], string(from)) {
			t.Errorf("this machine was asked %q", asked)
		}
		for _, r := range f.got("one") {
			if strings.HasPrefix(r, "pane.") || strings.HasPrefix(r, "tab.") {
				t.Errorf("the other machine got %s", r)
			}
		}
	})
}

func TestPutOnWindowsAsksOnceAboutANewTab(t *testing.T) {
	s := puttingOn(t, "windows", panes)
	s.free[s.ids[0]], s.free[s.ids[1]], s.free[s.ids[2]] = true, true, true
	s.putText("make")
	if got := s.sent(); len(got) != 1 || !strings.HasPrefix(got[0], api.MethodTabCreate) {
		t.Fatalf("sent %q", got)
	}
	pane := s.newTerminal()
	banner := clienttest.Screen(20, 5, "PowerShell")
	banner.Cursor.Y = 1
	s.server.Show(pane, banner)
	s.settle()
	s.again(putQuiet)
	s.again(putQuiet)
	s.wantPut() // the cursor does not stand behind a prompt
	prompt := clienttest.Screen(20, 5, "PS> ")
	prompt.Cursor.X = 4
	s.server.Show(pane, prompt)
	s.settle()
	s.again(putQuiet)
	s.wantPut() // it may still change
	s.free[pane] = true
	s.again(putQuiet)
	s.wantPut(s.pasteOf(pane, "make"))
	s.says("Put in, not sent")
	if s.retry != nil {
		t.Error("still waits")
	}
}

func TestPutOnWindowsGivesUpAfterOneRefusal(t *testing.T) {
	s := puttingOn(t, "windows", panes)
	s.putText("make")
	pane := s.newTerminal()
	s.sent()
	s.again(putPatience)
	s.wantPut(s.pasteOf(pane, "make"))
	if h := s.model.hint; !h.bad || !strings.Contains(h.text, "Not put in: ") {
		t.Errorf("says %q", h.text)
	}
	if s.retry != nil {
		t.Error("still waits")
	}
}

func TestPutOnWindowsLeavesTheClipboardUnread(t *testing.T) {
	s := putting3(t, panes)
	s.model.host.goos = "windows"
	s.model.texts.read = func() string {
		t.Error("read the clipboard")
		return ""
	}
	s.free[s.ids[1]] = true
	s.server.Copy(s.ids[1], "make all")
	s.settle()
	s.rightClick("pane:" + string(s.ids[1]))
	s.requests()
	s.choose(putLabel)
	s.settle()
	s.wantPut(s.pasteOf(s.ids[1], "make all"), s.focus(s.ids[1]))
}
