package ui

import (
	"encoding/json"
	"errors"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// TestMessagesAboutVersionsOfferTheUpdate finds texts about another version outside of the places that offer the
// update for them. A new one belongs to versionGap.
func TestMessagesAboutVersionsOfferTheUpdate(t *testing.T) {
	about := regexp.MustCompile(`(?i)too old|(older|newer) version|is older|update it there`)
	known := map[string]int{
		"outdated.go":    3,                     // the message itself
		"area.go":        1,                     // with its own button
		"prompt.go":      2,                     // notes of the window beside the dialog of versionGap
		"snippetsend.go": 1, "snippetuse.go": 1, // handed to tellOutdated
		"sudo.go":      1,                  // handed to tellOutdated
		"transfers.go": 2, "preview.go": 1, // in the list, with tellOutdated by cannotReach and tellCopyOutdated
		"setup.go": 1, "update.go": 1, // about the program, with their own buttons or nothing to update
		"snippetstatus.go":                        1, // about a file of a source
		filepath.Join("files", "many.go"):         1, // with Host.Outdated
		filepath.Join("overview", "largedraw.go"): 1, // with its own button
		"largelimits.go":                          2, // with their own button
		// The label of an action about the versions of a file.
		filepath.Join("files", "filebar.go"): 1, filepath.Join("files", "popup.go"): 1, filepath.Join("look", "actions.go"): 1,
	}
	found := map[string]int{}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		set := token.NewFileSet()
		if _, err := parser.ParseFile(set, path, src, parser.PackageClauseOnly); err != nil {
			return err
		}
		var s scanner.Scanner
		s.Init(token.NewFileSet().AddFile(path, -1, len(src)), src, nil, 0)
		for _, tok, lit := s.Scan(); tok != token.EOF; _, tok, lit = s.Scan() {
			if text, err := strconv.Unquote(lit); tok == token.STRING && err == nil && about.MatchString(text) {
				found[path]++
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for path, n := range found {
		if n != known[path] {
			t.Errorf("%s has %d texts about versions, want %d: say it with tellOutdated or Host.Outdated", path, n, known[path])
		}
	}
}

// behind is a fleet whose machine "one" runs a server of the version given, seen by a client of v2.0.0, with an
// open prompt whose server does not know how to write it.
func behind(t *testing.T, version string) (*fleet, *far) {
	t.Helper()
	highlight := promptHighlight
	promptHighlight = func() func(string) [][]tui.TextSpan { return nil }
	t.Cleanup(func() { promptHighlight = highlight })
	f, h := among(t, "one")
	f.versions["one"] = version
	f.model.side.Updates = &Updates{Running: "v2.0.0",
		Look:        func() (string, bool, error) { return "v3.0.0", true, nil },
		Installable: func() error { return nil }}
	h.in.State, h.in.Version = remote.Managed, "v1.0.0"
	f.servers["one"].Close()
	f.pass(time.Second)
	f.goTo("one")
	s := f.servers["one"]
	s.Describe(api.Pane{ID: firstPane, Status: api.StatusRunning, Agent: promptAgent})
	s.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return api.PromptOpened{Text: "fix it", State: "s"}, ""
	})
	for _, method := range []string{api.MethodPromptSend, api.MethodPromptWrite, api.MethodPromptInsert} {
		s.Refuse(method, api.CodeUnknownMethod)
	}
	f.settle()
	f.send(does(func(m *Model) { m.openPrompt(firstPane, nil) }))
	f.settle()
	f.typeText(" now")
	f.send(does(func(m *Model) { m.writePrompt(m.prompt(), true) }))
	f.settle()
	return f, h
}

func (f *fleet) keeps(text string) {
	f.t.Helper()
	for _, w := range f.model.prompts {
		if w.pane == firstPane {
			if got, _ := w.editor.Snapshot(); got != text {
				f.t.Errorf("the prompt reads %q, want %q", got, text)
			}
			return
		}
	}
	f.t.Error("the prompt is gone")
}

func TestOlderServerIsUpdated(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, h := behind(t, "v1.0.0")
		f.says(outdatedTitle, "Sending a prompt", "v2.0.0", "v1.0.0", "server on one is older")
		f.presses(updateThere)
		f.says("Update qcrew on one?")
		if d := f.dialog(); d.buttons[d.at] != "Cancel" {
			t.Errorf("%q is preselected", d.buttons[d.at])
		}
		f.presses("Cancel")
		f.keeps("fix it now")
		if len(h.done) != 0 {
			t.Errorf("unasked: %q", h.done)
		}
	})
}

func TestNewerProgramThereOnlyNeedsANewServer(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, h := behind(t, "v1.0.0")
		h.in.Version = "v2" // which Wanted takes as fitting
		f.versions["one"] = "v2.0.0"
		before := f.servers["one"]
		f.presses(updateThere)
		f.pass(time.Second)
		if f.servers["one"] == before || f.model.away() {
			t.Error("it did not connect anew")
		}
		if len(h.done) != 0 {
			t.Errorf("installed or restarted: %q", h.done)
		}
		f.keeps("fix it now")
	})
}

func TestKeptServerCanBeRestarted(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, h := behind(t, "v1.0.0")
		h.in.Version, h.sessions = "v2", []string{"default"}
		f.model.machine.kept = map[string]string{"one": "it has programs that would end"}
		f.presses("Close")
		f.send(does(func(m *Model) { m.tellOutdated(f.id("one"), "Using sudo") }))
		f.says("programs that would end", "Restarting the server there ends that")
		f.presses(restartThere)
		f.says("Restart qcrew on one?")
		if d := f.dialog(); d.buttons[d.at] != "Not now" {
			t.Errorf("%q is preselected", d.buttons[d.at])
		}
		f.presses("Restart")
		if !slices.Equal(h.done, []string{"restart default"}) {
			t.Errorf("did %q", h.done)
		}
		f.keeps("fix it now")
		f.model.side.Setup = nil
		f.send(does(func(m *Model) { m.tellOutdated(f.id("one"), "Using sudo") }))
		f.says("qcrew session restart default")
	})
}

func TestOlderServerHereIsForDoctor(t *testing.T) {
	f, _ := claude(t, wide, 40)
	f.model.side.Updates = &Updates{Running: "v1.2.0"}
	f.model.side.Session = "work"
	older := func() *dialog {
		f.model.showGap(f.model.versionGap(machines.Own, "Using sudo", "v1.1.0"))
		return f.model.pop.(*dialog)
	}
	if d := older(); len(d.buttons) != 1 || !strings.Contains(strings.Join(d.lines, " "), "qcrew session restart work") {
		t.Errorf("without Doctor: %q %q", d.buttons, d.lines)
	}
	f.press("esc")
	withSetup(f, "work")
	if d := older(); d.buttons[0] != openDoctor {
		t.Fatalf("buttons %q", d.buttons)
	}
	f.on("choice:0")
	f.settle()
	f.doctor()
}

func TestOlderClientIsUpdated(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := behind(t, "v3.0.0")
		f.says("This qcrew is older", "v2.0.0", "v3.0.0")
		f.presses(updateHere)
		f.pass(time.Second)
		if d := f.dialog(); d.buttons[d.at] != "Later" {
			t.Errorf("%q is preselected", d.buttons[d.at])
		}
		f.presses("Later")
		f.keeps("fix it now")
	})
}

func TestFailedUpdateKeepsThePrompt(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := behind(t, "v3.0.0")
		f.model.side.Updates.Look = func() (string, bool, error) { return "", false, errors.New("no network") }
		f.presses(updateHere)
		f.pass(time.Second)
		f.says("no network")
		f.keeps("fix it now")
	})
}

func TestWaysWhereNothingCanBeDone(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := behind(t, "dev")
		f.says("cannot be compared", "qcrew update")
		f.presses("Close")
		f.versions["one"] = ""
		f.model.side.Updates.Installable = func() error { return errors.New("update it the way you installed it") }
		f.send(does(func(m *Model) { m.showGap(m.versionGap(f.id("one"), "Copying files", "v3.0.0")) }))
		f.says("the way you installed it")
		if d := f.dialog(); len(d.buttons) != 1 {
			t.Errorf("buttons %q", d.buttons)
		}
		f.presses("Close")
		f.model.side.Setup = nil
		f.send(does(func(m *Model) { m.showGap(m.versionGap(f.id("one"), "Copying files", "v1.0.0")) }))
		f.says("qcrew update")
		if d := f.dialog(); len(d.buttons) != 1 {
			t.Errorf("buttons %q", d.buttons)
		}
	})
}

func TestMissingTabsAndFilesOfferTheUpdate(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one")
		f.versions["one"] = "v1.0.0"
		f.lacks["one"] = []string{proto.CapTabKinds, proto.CapTransfer}
		f.model.side.Updates = &Updates{Running: "v2.0.0"}
		f.servers["one"].Close()
		f.pass(time.Second)
		f.goTo("one")
		f.send(does(func(m *Model) { m.openTab(api.TabOpen{Kind: "git"}, nil) }))
		f.says("Git tab", "older")
		f.presses("Close")
		f.send(does(func(m *Model) { m.upload(m.machine.now.ID, api.FilesAt{Root: "/srv"}, false) }))
		f.says("Copying files")
		f.presses("Close")
		if f.model.machine.now.ID == machines.Own {
			t.Error("the user was moved")
		}
	})
}

// The next client gets the text whether the installation worked or left the version as it was.
func TestPromptsGoOverAnUpdateAndAFailedOne(t *testing.T) {
	dir := t.TempDir()
	f, id := claude(t, wide, 24)
	f.model.side.Prompts.Dir = dir
	f.model.side.Updates = &Updates{Running: "v1.0.0"}
	f.model.openPrompt(id, nil)
	f.settle()
	f.typeText("und more")
	f.press("left", "left")
	line, column := f.model.prompt().editor.Position()
	want := f.promptText()
	f.send(does(func(m *Model) { m.askUpdate("v2.0.0", "", false) }))
	d, ok := f.model.pop.(*dialog)
	if !ok || d.buttons[d.at] != "Update now" {
		t.Fatalf("asks %+v", f.model.pop)
	}
	f.acceptsUpdate()
	f.holdsOnePrompt(dir)
	// After a failed installation the client of the same version opens the session again.
	side := &Sidebar{Narrow: func() int { return 0 }, Prompts: &Prompts{Dir: dir}, Updates: &Updates{Running: "v1.0.0"}}
	next := startSide(t, wide, 24, side, nil)
	next.opensAs(config.PromptBelow)
	next.describe(id)
	next.settle()
	next.restored(id, want, line, column)
	if files, _ := filepath.Glob(filepath.Join(dir, "*")); len(files) != 0 {
		t.Errorf("left %q", files)
	}
	for _, r := range next.requests() {
		if strings.HasPrefix(r, "prompt.send") || strings.HasPrefix(r, "prompt.write") {
			t.Errorf("sent: %s", r)
		}
	}
}

// acceptsUpdate presses "Update now" in the open question, whose button goes to the end of the news first.
func (f *fixture) acceptsUpdate() {
	f.t.Helper()
	for range 5 {
		if !f.model.done {
			f.send(keys("enter")...)
		}
	}
	if !f.model.done || f.model.side.Updates.Chosen != "v2.0.0" {
		f.t.Fatalf("done %t, chosen %q", f.model.done, f.model.side.Updates.Chosen)
	}
}

// holdsOnePrompt wants one file for the next client in dir, and no draft.
func (f *fixture) holdsOnePrompt(dir string) {
	f.t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(files) != 1 || len(f.model.side.Prompts.Kept) != 0 {
		f.t.Fatalf("files %q, drafts %q", files, f.model.side.Prompts.Kept)
	}
	if held, _ := filepath.Match(heldPattern, filepath.Base(files[0])); !held {
		f.t.Errorf("kept as %s", files[0])
	}
	if info, err := os.Stat(files[0]); err != nil || info.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		f.t.Errorf("mode %v %v", info.Mode(), err)
	}
}

// restored wants the window of pane with text and the cursor where it was.
func (f *fixture) restored(pane state.ID, text string, line, column int) {
	f.t.Helper()
	w := f.model.promptOf(pane)
	if w == nil {
		f.t.Fatal("no window")
	}
	got, _ := w.editor.Snapshot()
	if l, c := w.editor.Position(); got != text || l != line || c != column || !w.modified() {
		f.t.Errorf("text %q at %d:%d, want %q at %d:%d, modified %t", got, l, c, text, line, column, w.modified())
	}
}
