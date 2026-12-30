package git

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

var (
	ctrlS = tea.Key{Code: 's', Mod: tea.ModCtrl}
	space = tea.Key{Code: tea.KeySpace, Text: " "}
)

// sent returns the changing requests since the last call, without their params where want is shorter.
func (f *fixture) sent(want ...string) {
	f.t.Helper()
	got := f.disk.sent
	f.disk.sent = nil
	if len(got) != len(want) {
		f.t.Fatalf("sent %q, want %q", got, want)
	}
	for i, w := range want {
		if !strings.HasPrefix(got[i], w) && !strings.Contains(got[i], w) {
			f.t.Fatalf("sent %q, want %q", got[i], w)
		}
	}
}

func staged() *disk {
	d := demo()
	r := d.byName[""]
	r.changes[0].Revision = "r-main"
	return d
}

func TestStageByButtonKeyAndMenu(t *testing.T) {
	f := opened(t, 120, 24, staged())
	f.click("M main.go") // the staged side comes first
	f.click(" Unstage ")
	f.sent(`git.unstage {"space":`)
	f.press(space)
	f.sent(api.MethodGitUnstage)
	f.press(letter('a'))
	f.sent(`"all":true`)
	f.rightClick("M docs/guide.md")
	f.click("Stage file")
	f.sent(`"path":"docs/guide.md"`)
}

func TestStageMarkedLines(t *testing.T) {
	f := opened(t, 120, 24, staged())
	f.click("M docs/guide.md")
	f.click("+ # The guide")
	f.click("Stage lines")
	f.sent(`"lines":[{"hunk":0,"line":1}]`)
	// A click on the head takes the whole hunk, a second one gives it back.
	f.click("@@ -1,2")
	f.press(letter('s'))
	f.sent(`"lines":[{"hunk":0,"line":0},{"hunk":0,"line":1}]`)
	f.press(enter, down, space, letter('s'))
	f.sent(`"lines":[{"hunk":0,"line":0}]`)
	f.press(letter('S'))
	f.sent(`"lines":[{"hunk":0,"line":0},{"hunk":0,"line":1}]`)
}

func TestDiscardAsks(t *testing.T) {
	f := opened(t, 120, 24, staged())
	f.click("M docs/guide.md")
	f.click(" Discard ")
	f.see("Discard changes?", "docs/guide.md", "Everything changed in docs/guide.md", "goes to the trash")
	f.click("Cancel")
	f.sent()
	f.press(letter('d'))
	f.press(enter)
	f.sent(`"confirm":true`)
}

func TestDiscardOffersUndo(t *testing.T) {
	f := opened(t, 120, 24, staged())
	f.server.Answer(api.MethodGitDiscard, func(json.RawMessage) (any, string) { return api.GitDiscarded{Undo: "u1"}, "" })
	var asked api.FilesUndo
	f.server.Answer(api.MethodFilesUndo, func(raw json.RawMessage) (any, string) {
		_ = json.Unmarshal(raw, &asked)
		return api.FilesUndone{Entries: []api.EntryUndone{{Path: "a", To: "a", Status: api.FileUndone}}}, ""
	})
	f.click("M docs/guide.md")
	f.click(" Discard ")
	f.press(enter)
	f.see("guide.md discarded")
	f.server.Requests()
	f.click("Undo")
	f.see("Undone")
	if asked.Undo != "u1" {
		t.Errorf("%+v", asked)
	}
	if got := f.methods(); !slices.Contains(got, api.MethodGitStatus) {
		t.Errorf("the changes are not read again: %v", got)
	}
}

func TestDiscardOnAnOldServerSaysWhereTheCopyIs(t *testing.T) {
	f := opened(t, 120, 24, staged(), proto.CapFilesTrash)
	f.click("M docs/guide.md")
	f.click(" Discard ")
	f.see("A copy stays in the state folder of the server.")
}

func TestRefusedChangeIsSaid(t *testing.T) {
	d := staged()
	d.refuse = true
	f := opened(t, 120, 24, d)
	f.press(space)
	f.see("refused")
}

func TestCommitMessageStaysUntilItIsCommitted(t *testing.T) {
	d := staged()
	d.committed = api.GitCommitted{Status: api.CommitFailed, Output: []string{"hook: no tabs", "second line"}, Hint: "Do this next."}
	f := opened(t, 120, 24, d)
	f.press(letter('c'))
	f.send(tea.PasteMsg{Content: "Fix it\n\nBecause."})
	f.settle()
	f.see("Commit message", "Fix it", "Because.")
	if f.area.Unsaved() != ui.WorkAtRisk {
		t.Error("the typed message is not reported as unsaved")
	}
	f.press(ctrlS)
	f.sent(`"message":"Fix it\n\nBecause."`)
	f.see("hook: no tabs", "second line", "Do this next.")
	f.click(" Close ")
	f.see("Because.")
	f.press(esc)
	f.press(letter('c'))
	f.see("Because.")
	d.committed = api.GitCommitted{Status: api.CommitDone, Summary: "[main 1] Fix it"}
	f.entry(buttonSubmit)
	f.see("Committed: [main 1] Fix it")
	if f.area.Unsaved() != ui.WorkNone {
		t.Error("a committed message is still unsaved")
	}
}

func TestAmendAsksBeforeRewritingAPushedCommit(t *testing.T) {
	d := staged()
	d.last = api.GitLast{Message: "Old subject", Published: true}
	d.committed = api.GitCommitted{Status: api.CommitPublished}
	f := opened(t, 120, 24, d)
	f.press(letter('C'))
	f.see("Amend the last commit", "Old subject")
	f.sent(api.MethodGitCommitLast)
	f.entry(buttonSubmit)
	f.see("force push")
	f.sent(`"amend":true`)
	d.committed = api.GitCommitted{Status: api.CommitDone, Summary: "amended"}
	f.press(enter)
	f.sent(`"rewrite":true`)
	f.see("Committed: amended")
}
