package files

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const mainGo = "main.go"

func TestEditAndSave(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.see("Cancel   Save", "package main")
	f.requests()
	f.press(save)
	if got := f.requests(); slices.Contains(got, api.MethodFilesWrite) {
		t.Errorf("an unchanged file was written: %q", got)
	}
	f.type_("//")
	f.press(save)
	f.see("Saved.")
	if w := d.written; len(w) != 1 || w[0].Revision == "" || !strings.HasPrefix(w[0].Text, "//package main\n") {
		t.Fatalf("written %+v", w)
	}
	f.press(esc)
	f.see("‹ Files", "Edit", "//package main")
}

func TestListsGoOnInMarkdownOnly(t *testing.T) {
	for name, want := range map[string]string{"notes.md": "- one\n- ", "notes.MARKDOWN": "- one\n- ", mainGo: "- one\n"} {
		d := demo()
		d.folders[key(d.root, "")] = []api.FileEntry{file(name)}
		d.files[key(d.root, name)] = text("- one")
		f := editing(t, 100, 24, d, name)
		f.press(end, enter)
		if got := f.text(); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestEditingKeepsBytes(t *testing.T) {
	for name, content := range map[string]api.FileContent{
		"crlf":  {Status: api.FileText, Text: "a\r\nb\tc\r\n\x01d", Encoding: "utf-8-bom", EOL: api.EOLCRLF},
		"mixed": {Status: api.FileText, Text: "a\r\nb\nc\rd\n", Encoding: "utf-16le", EOL: api.EOLMixed},
	} {
		t.Run(name, func(t *testing.T) {
			d := demo()
			content.Size = int64(len(content.Text))
			d.files[key(d.root, mainGo)] = content
			f := editing(t, 100, 24, d, mainGo)
			f.type_("x")
			f.press(save)
			w := d.written[0]
			if w.Text != "x"+content.Text || w.Encoding != content.Encoding || w.EOL != content.EOL {
				t.Errorf("written %q %q %q, want %q", w.Text, w.Encoding, w.EOL, "x"+content.Text)
			}
		})
	}
}

// changedOnDisk edits main.go while another program writes it.
func changedOnDisk(t *testing.T) (*fixture, *disk) {
	t.Helper()
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.type_("mine ")
	f.onDisk(func(d *disk) { d.files[key(d.root, mainGo)] = text("package other\n") })
	return f, d
}

func TestSavingAChangedFileAsks(t *testing.T) {
	f, d := changedOnDisk(t)
	f.press(save)
	f.see("File changed", "Compare", "Overwrite", "Load file", "Cancel")
	if got := d.files[key(d.root, mainGo)].Text; got != "package other\n" {
		t.Fatalf("the file was overwritten: %q", got)
	}
	f.click(" Compare ")
	f.see("- on disk  + yours", "- package other", "+ mine package main")
	f.snapshot("compare")
	f.onDisk(func(d *disk) { d.files[key(d.root, mainGo)] = text("package third\n") })
	f.click("Overwrite")
	// What was compared is gone: the write is refused and asked again.
	f.see("File changed")
	if got := d.files[key(d.root, mainGo)].Text; got != "package third\n" {
		t.Fatalf("the file was overwritten: %q", got)
	}
	f.click(" Overwrite ")
	f.see("Saved.")
	if got := d.files[key(d.root, mainGo)].Text; !strings.HasPrefix(got, "mine package main") {
		t.Errorf("the file holds %q", got)
	}
}

func TestSavingCancelKeepsAndLoadDiscards(t *testing.T) {
	f, d := changedOnDisk(t)
	f.press(save)
	f.press(esc)
	f.see("Changed on disk.", "mine package main")
	f.press(save)
	f.click(" Cancel ")
	f.click("Load file")
	f.see("will be lost")
	f.click(" Load file ")
	f.see("package other")
	f.gone("Changed on disk.", "mine")
	if len(d.drafts) != 0 {
		t.Errorf("a draft stayed: %v", d.drafts)
	}
}

func TestAChangeWhileEditingWarns(t *testing.T) {
	f, d := changedOnDisk(t)
	f.refresh()
	f.see("Changed on disk.", "Compare", "Overwrite", "Load file", "mine package main")
	if len(d.written) != 0 {
		t.Fatal("something was written")
	}
	// Without own changes the new content is just loaded.
	clean := demo()
	g := editing(t, 100, 24, clean, mainGo)
	g.onDisk(func(d *disk) { d.files[key(d.root, mainGo)] = text("package other\n") })
	g.refresh()
	g.see("package other", "loaded again")
}

func TestAGoneFileIsCreatedAgainOrDiscarded(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.type_("mine ")
	f.onDisk(func(d *disk) { delete(d.files, key(d.root, mainGo)) })
	f.press(save)
	f.see("File gone", "Create again", "Discard")
	f.click(" Create again ")
	f.see("Saved.")
	if got := d.files[key(d.root, mainGo)].Text; !strings.HasPrefix(got, "mine ") {
		t.Errorf("the file holds %q", got)
	}
}

func TestClosingWithChangesAsks(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.type_("mine ")
	f.pause()
	f.press(esc)
	f.see("Unsaved changes", "Save", "Discard", "Cancel")
	f.click(" Cancel ")
	f.see("mine package main")
	f.click("Cancel")
	f.click(" Discard ")
	f.see("‹ Files", "Edit")
	f.gone("mine")
	if len(d.drafts) != 0 || len(d.written) != 0 {
		t.Errorf("drafts %v, written %v", d.drafts, d.written)
	}

	f.click("Edit")
	f.type_("kept ")
	f.press(esc)
	f.press(enter) // the first choice saves
	f.see("‹ Files", "Edit", "kept package main")
	if len(d.written) != 1 || len(d.drafts) != 0 {
		t.Errorf("written %v, drafts %v", d.written, d.drafts)
	}
}

func TestDraftsAreKeptAndOffered(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.type_("abc")
	f.requests()
	if len(d.drafts) != 0 {
		t.Fatal("a draft before the pause")
	}
	f.pause()
	if w := d.drafts[key(d.root, mainGo)]; !strings.HasPrefix(w.Text, "abcpackage") || w.Revision == "" {
		t.Fatalf("draft %+v", w)
	}
	f.type_("d")
	f.leave() // hiding stores at once
	if w := d.drafts[key(d.root, mainGo)]; !strings.HasPrefix(w.Text, "abcdpackage") {
		t.Fatalf("draft %+v", w)
	}
	f.click("Files")
	f.see("abcdpackage main") // the editing stays

	// Another client of the same server finds the draft.
	f.onDisk(func(d *disk) { d.files[key(d.root, mainGo)] = text("package other\n") })
	g := opened(t, 100, 24, d)
	g.open(mainGo)
	g.click("Edit")
	g.see("Draft found", "changed since", "Restore", "Discard")
	g.click(" Restore ")
	g.see("abcdpackage main", "Changed on disk.")
	g.press(save)
	g.see("File changed")
	if got := d.files[key(d.root, mainGo)].Text; got != "package other\n" {
		t.Errorf("the file holds %q", got)
	}

	h := opened(t, 100, 24, d)
	h.open(mainGo)
	h.click("Edit")
	h.click(" Discard ")
	h.see("package other")
	if len(d.drafts) != 0 {
		t.Errorf("drafts %v", d.drafts)
	}
}

func TestOneDraftRequestAtATime(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.type_("a")
	b := f.area.at.edit
	f.requests()
	f.area.syncDraft(b)
	f.area.changed(b)
	f.area.syncDraft(b)
	if !b.draft.sending || b.draft.stored == b.changes {
		t.Fatal("no request under way")
	}
	f.settle()
	got := f.requests()
	if n := len(slices.DeleteFunc(got, func(m string) bool { return m != api.MethodDraftWrite })); n != 2 {
		t.Errorf("%d draft requests, want the first and the newest", n)
	}
	if b.draft.stored != b.changes {
		t.Errorf("the newest draft was not sent: %d of %d", b.draft.stored, b.changes)
	}
}

func TestSavingAndDiscardingLeaveNoDraft(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.type_("a")
	b := f.area.at.edit
	f.requests()
	// The save waits for the draft under way, so it cannot bring it back.
	f.area.syncDraft(b)
	f.area.save(b, false)
	f.settle()
	got := f.requests()
	at, to := slices.Index(got, api.MethodDraftWrite), slices.Index(got, api.MethodFilesWrite)
	if at < 0 || to < at || len(d.drafts) != 0 {
		t.Errorf("requests %q, drafts %v", got, d.drafts)
	}
	f.type_("b")
	b = f.area.at.edit
	f.area.syncDraft(b)
	f.area.discard(b)
	f.pause()
	if len(d.drafts) != 0 {
		t.Errorf("drafts %v", d.drafts)
	}
}

func TestWithoutDraftsTheEditorSaysSo(t *testing.T) {
	d := demo()
	d.noDrafts = true
	f := editing(t, 100, 24, d, mainGo)
	f.see("Drafts are not kept here.")
}

// Another client or a command closes the tab while the last change is not sent yet.
func TestTabClosedElsewhereKeepsTheDraftOrAsks(t *testing.T) {
	closed := func(d *disk) *fixture {
		f := editing(t, 100, 24, d, mainGo)
		f.type_("a")
		_, tab := f.client.Tab()
		f.server.Change(func(s *state.Session) { _ = s.CloseTab(tab.ID) })
		f.settle()
		return f
	}
	d := demo()
	f := closed(d)
	if w := d.drafts[key(d.root, mainGo)]; !strings.HasPrefix(w.Text, "apackage") {
		t.Errorf("draft %+v", w)
	}
	f.gone("was closed")

	lost := demo()
	lost.noDrafts = true
	g := closed(lost)
	g.see("Files was closed", "kept nowhere else")
	g.press(enter)
	g.settle()
	g.see("apackage main")
}

func TestDetachKeepsTheDraftOrAsks(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.type_("a")
	f.press(ctrl('b'))
	f.type_("detach")
	f.press(enter)
	f.settle()
	if !f.quit || len(d.drafts) != 1 {
		t.Fatalf("quit %v, drafts %v", f.quit, d.drafts)
	}

	lost := demo()
	lost.noDrafts = true
	g := editing(t, 100, 24, lost, mainGo)
	g.type_("a")
	g.press(ctrl('b'))
	g.type_("detach")
	g.press(enter)
	g.see("Detach?", "cannot be kept")
	if g.quit {
		t.Fatal("detached without asking")
	}
	g.press(esc)
	g.see("apackage main")
	g.press(ctrl('b'))
	g.type_("detach")
	g.press(enter)
	g.click("Detach ")
	if !g.quit {
		t.Error("did not detach")
	}
}

func TestClosingTheSpaceNamesUnsavedChanges(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.type_("a")
	f.press(ctrl('b'))
	f.type_("close the space")
	f.press(enter)
	f.see("Close space?", "Unsaved changes in Files are kept as a draft.")
	if len(d.drafts) != 1 {
		t.Errorf("drafts %v", d.drafts)
	}
}

func TestTheExternalEditor(t *testing.T) {
	d := demo()
	d.editing = api.FileEditing{External: true}
	f := opened(t, 100, 24, d)
	f.open(mainGo)
	f.click("Edit")
	if f.area.at.edit != nil {
		t.Fatal("the own editor opened")
	}
	f.onDisk(func(d *disk) { d.editing.Reason = "neither VISUAL nor EDITOR is set" })
	f.click("Files")
	f.click("Edit")
	f.see("External editor", "neither VISUAL nor EDITOR is set", "Edit here")
	f.click(" Edit here ")
	f.see("Cancel   Save")
}

func TestMouseInTheEditor(t *testing.T) {
	t.Setenv("PATH", "")
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	x, y := f.at("main()")
	f.tap(x, y)
	f.settle()
	f.type_("Z")
	if !strings.Contains(f.text(), "func Zmain()") {
		t.Fatalf("the click set no cursor: %q", f.text())
	}
	f.click("undo")
	if strings.Contains(f.text(), "Z") {
		t.Errorf("undo: %q", f.text())
	}
	x, y = f.at("package")
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseMotionMsg{Button: tea.MouseLeft, X: x + 7, Y: y},
		tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x + 7, Y: y})
	f.press(tea.Key{Code: 'c', Mod: tea.ModAlt})
	if !f.copied {
		t.Error("nothing was copied")
	}
	f.send(tea.PasteMsg{Content: "library\nfoo"})
	f.settle()
	if !strings.HasPrefix(f.text(), "library\nfoo main\n") {
		t.Errorf("paste %q", f.text())
	}
	f.press(undo)
	if !strings.HasPrefix(f.text(), "package main\n") {
		t.Errorf("a paste is one step: %q", f.text())
	}
	f.click("search")
	f.type_("println")
	f.see("println")
	f.press(esc)
	f.see("Cancel   Save")
}

func TestNarrowAndLowEditor(t *testing.T) {
	f := editing(t, 90, 20, demo(), mainGo)
	f.send(tea.WindowSizeMsg{Width: 20, Height: 12})
	f.settle()
	f.type_("x")
	f.see("Cancel", "Save", "xpackage")
	f.snapshotArea("editor_narrow", 20, 12)
	f.press(esc)
	f.see("Save", "Discard", "Cancel")
	f.snapshot("unsaved_narrow")
	f.send(tea.WindowSizeMsg{Width: 40, Height: 6})
	f.press(esc)
	f.see("xpackage")
}

func TestEditingStaysWithItsSpace(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.type_("mine ")
	first := f.area
	f.client.Act(api.MethodSpaceCreate, api.SpaceCreate{Name: "other", Focus: true})
	f.settle()
	f.click("Files")
	f.see("main.go")
	f.gone("mine package")
	if f.area == first || first.shown {
		t.Error("the files of both spaces are the same")
	}
	if len(d.drafts) != 1 {
		t.Errorf("drafts %v", d.drafts)
	}
	f.client.Act(api.MethodSpaceSelect, api.Target{ID: first.at.space})
	f.settle()
	f.see("mine package main")
}

func TestEditingStartsWhereTheFileWasRead(t *testing.T) {
	d := demo()
	var lines strings.Builder
	for i := range 200 {
		fmt.Fprintf(&lines, "row %d\n", i+1)
	}
	d.files[key(d.root, mainGo)] = text(lines.String())
	f := opened(t, 100, 24, d)
	f.open(mainGo)
	f.press(tea.Key{Code: tea.KeyPgDown}, tea.Key{Code: tea.KeyPgDown}, tea.Key{Code: tea.KeyPgDown})
	first := f.area.topLine(f.area.at.file.view) + 1
	f.click("Edit")
	if line, _ := f.area.at.edit.editor.Position(); first < 20 || line != first {
		t.Errorf("line %d instead of %d", line, first)
	}
}
