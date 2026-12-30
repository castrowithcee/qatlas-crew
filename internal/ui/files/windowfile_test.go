package files

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/secretfill"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

var keyX = tea.Key{Code: 'X', Text: "X"}

// inEditor has the window edit main.go, which now starts with an X.
func (f *fixture) inEditor() *File {
	f.t.Helper()
	f.open("▯ main.go")
	f.click("Edit")
	f.press(keyX)
	if f.editor() == nil {
		f.t.Fatalf("no editor\n%s", strings.Join(f.screen(), "\n"))
	}
	return f.file()
}

func (f *fixture) wantOnDisk(d *disk, path, start string) {
	f.t.Helper()
	f.settle()
	if got := d.files[key(d.root, path)].Text; !strings.HasPrefix(got, start) {
		f.t.Errorf("%s is %q, want %q", path, got, start)
	}
}

func TestAFileOpensBesideItsFolder(t *testing.T) {
	d := demo()
	f := roaming(t, "", d, api.Dirs{Path: "/work/demo"})
	sp, _ := f.client.Tab()
	tabs := len(sp.Tabs)
	f.open("main.go")
	f.see("▱ demo", "▯ main.go ×", "println", "Edit", "Copy path", "/work/demo/main.go")
	f.gone("Insert path", "docs/")
	f.snapshot("window_file")
	f.press(tea.Key{Code: 'i', Text: "i"}) // which no terminal gets

	f.press(tea.Key{Code: 'e', Text: "e"})
	f.press(keyX)
	f.see("● main.go", "Generate", "Save")
	f.press(save)
	f.see("Saved.")
	f.gone("● main.go")
	f.wantOnDisk(d, mainGo, "Xpackage")
	f.press(esc) // leaves the editor
	f.see("Edit")
	f.press(esc) // and this the file, which stays open
	f.see("docs/", "▯ main.go")
	f.press(enter)
	if f.file() == nil || len(f.opened) != 1 {
		t.Errorf("%d files were opened\n%s", len(f.opened), strings.Join(f.screen(), "\n"))
	}
	f.press(esc)
	f.click("main.go")
	f.press(tea.Key{Code: 'e', Text: "e"})
	if f.editor() == nil || len(f.opened) != 1 {
		t.Error("the key of the list does not lead to the editor")
	}
	if sp, _ = f.client.Tab(); len(sp.Tabs) != tabs {
		t.Errorf("the space has %d tabs", len(sp.Tabs))
	}
}

// labels are the names of actions, without the state some have.
func labels(all []look.Action) (out []string) {
	for _, a := range all {
		out = append(out, a.Label)
	}
	return out
}

// lacking are the names of here that there has not.
func lacking(here, there []string) (out []string) {
	for _, one := range here {
		if !slices.Contains(there, one) {
			out = append(out, one)
		}
	}
	return out
}

// Only what is about a terminal or a space is missing in the window, in every state of a file and in the list.
func TestTheWindowHasEachFunctionOfAFile(t *testing.T) {
	kinds := func() *disk {
		d := demo()
		d.folders[key(d.root, "")] = append(d.folders[key(d.root, "")], file("page.html"), file("keys.env"))
		d.files[key(d.root, "page.html")], d.files[key(d.root, "keys.env")] = text("<p>"), text("PASSWORD=\n")
		return d
	}
	inSpace, inWindow := opened(t, 180, 24, kinds()), roaming(t, "", kinds(), api.Dirs{Path: "/work/demo"})
	inWindow.send(tea.WindowSizeMsg{Width: 180, Height: 24})
	menu := func(f *fixture) (out []string) {
		for _, c := range f.area.choices(f.area.at.about()) {
			out = append(out, c.Label)
		}
		for i := range out {
			out[i], _, _ = strings.Cut(out[i], " into ") // the name of a terminal
		}
		return append(out, labels(f.area.Actions())...)
	}
	only := func(what string, got, want []string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: the window lacks %q, want %q", what, got, want)
		}
	}
	for _, name := range []string{mainGo, "page.html", "docs/"} {
		inSpace.click(name)
		inWindow.click(name)
		only("the list at "+name, lacking(menu(inSpace), menu(inWindow)), []string{"Insert path"})
	}
	for _, name := range []string{mainGo, "page.html", "keys.env"} {
		for _, f := range []*fixture{inSpace, inWindow} {
			blameDisk(f)
			f.open("▯ " + name)
		}
		both := func(state string, want ...string) {
			t.Helper()
			only(name+" "+state, lacking(labels(inSpace.file().Actions()), labels(inWindow.file().Actions())), want)
		}
		both("read", "Insert path")
		for _, f := range []*fixture{inSpace, inWindow} {
			f.file().do(doBlame)
			f.settle()
		}
		both("blamed", "Insert path")
		for _, f := range []*fixture{inSpace, inWindow} {
			f.click("Edit")
			f.press(keyX)
		}
		both("edited")
		inWindow.press(esc)
		inWindow.click("Discard")
		inWindow.press(esc, esc)
		inSpace.click("▱ Files")
	}
}

func TestBlameOfAFileInTheWindow(t *testing.T) {
	f := roaming(t, "", demo(), api.Dirs{Path: "/work/demo"}).blamed()
	f.see("aaaaaaa", "bbbbbbb", "Hide blame")
	f.click("aaaaaaa") // the space of a commit is missing, so its other choices show
	f.see("Before this commit", "Copy hash")
	f.gone("Show commit")
	f.click("Before this commit")
	f.see("package older", "Newer version")
	f.press(esc, esc)
	f.see("Blame", "Edit")
}

func TestPlacesLeaveAFileOpen(t *testing.T) {
	f := roaming(t, "", demo(), api.Dirs{Path: "/work/demo"})
	file := f.inEditor()
	f.click("Whole disk")
	f.see("● main.go", "Whole disk")
	if f.file() != nil {
		t.Errorf("the file shows\n%s", strings.Join(f.screen(), "\n"))
	}
	f.click("Home")
	f.see("docs/", "● main.go")
	if got := f.area.Folder(); got.Root != "/work/demo" || !file.Editing() {
		t.Errorf("shows %+v, edits %t", got, file.Editing())
	}

	// Without its folder the file stays, and the place gets a tab of its own.
	f.click("▱ demo")
	f.click("×")
	f.see("● main.go")
	f.gone("▱ demo")
	f.press(esc) // the text is not saved
	f.click("Cancel")
	f.click("Home")
	f.see("● main.go", "▱ demo", "docs/")
}

// The same path on two machines is two files, with a draft each.
func TestAFileIsSavedOnTheMachineOfItsTab(t *testing.T) {
	f := windowAbroad(t)
	d2 := demo()
	d2.serve(f.servers["two"])
	f.servers["two"].SetDirs(api.Dirs{Path: d2.root})
	d2.files[key(d2.root, mainGo)] = text("package two\n")
	first := f.inEditor()
	f.pause()
	f.onlyOne(api.MethodFilesRead, api.MethodDraftRead, api.MethodDraftWrite)
	if len(f.disk.drafts) != 1 || first.Unsaved() != ui.WorkStored {
		t.Fatalf("drafts %+v, state %d", f.disk.drafts, first.Unsaved())
	}

	f.click("● two")
	f.client = f.area.client
	f.settle()
	f.see("● one: main.go", "two: demo")
	f.open("▯ main.go")
	f.gone("kept as a draft") // that is one of the other machine
	f.click("Edit")
	f.gone("Draft found")
	f.press(tea.Key{Code: 'Y', Text: "Y"})
	f.press(save)
	f.wantOnDisk(d2, mainGo, "Ypackage two")
	f.wantOnDisk(f.disk, mainGo, "package main")
	f.asked("two")

	f.click("● one: main.go")
	f.client = first.client
	f.press(save)
	f.wantOnDisk(f.disk, mainGo, "Xpackage main")
	f.wantOnDisk(d2, mainGo, "Ypackage two")
	f.onlyOne(api.MethodFilesWrite)
}

func TestAFileOfRootInTheWindow(t *testing.T) {
	f := sudoOn(t, sudoDisk(), 24, api.SudoFiveMinutes, false)
	f.server.SetDirs(api.Dirs{Path: "/work/demo"})
	f.window()
	f.open("secret.conf")
	f.see("Password for sudo", "/work/demo/secret.conf")
	f.type_(typed)
	f.press(enter)
	f.see("listen 8080", "Belongs to root.", "End sudo")
	f.click("Edit")
	f.press(keyX)
	f.click("×") // no draft of it is kept
	f.see("Close tab?", "Unsaved changes will be lost.")
	f.click("Cancel")
	f.press(save)
	f.wantOnDisk(f.disk, "secret.conf", "Xlisten")

	f.press(keyX)
	f.click("×")
	f.press(enter)
	f.gone("secret.conf ×", "was closed")
	f.wantOnDisk(f.disk, "secret.conf", "Xlisten")
}

func TestClosingAFileOfTheWindowWithChanges(t *testing.T) {
	d := demo()
	f := roaming(t, "", d, api.Dirs{Path: "/work/demo"})
	f.inEditor()
	f.click("×")
	f.see("Close tab?", "Unsaved changes are kept as a draft.")
	f.click("Cancel")
	if got := f.text(); !strings.HasPrefix(got, "Xpackage") {
		t.Fatalf("the editor holds %q", got)
	}
	f.click("×")
	f.press(enter)
	f.see("docs/")
	f.gone("main.go ×")
	if got := d.drafts[key(d.root, mainGo)].Text; !strings.HasPrefix(got, "Xpackage") {
		t.Errorf("the draft is %q", got)
	}
	f.open("▯ main.go")
	f.see("Unsaved changes are kept as a draft.", "● main.go")
	f.click("Edit")
	f.click("Restore")
	if got := f.text(); !strings.HasPrefix(got, "Xpackage") {
		t.Errorf("restored %q", got)
	}
}

// What a server refuses to keep comes back or goes only if the user says so.
func TestADraftThatIsRefusedAfterClosing(t *testing.T) {
	f := roaming(t, "", demo(), api.Dirs{Path: "/work/demo"})
	f.server.Answer(api.MethodDraftWrite, func(json.RawMessage) (any, string) { return nil, api.CodeInvalid })
	file := f.inEditor()
	f.click("×")
	f.press(enter)
	f.see("main.go was closed", "/work/demo/main.go are kept", "nowhere else.")
	f.click("Open again")
	if f.file() != file || !strings.HasPrefix(f.text(), "Xpackage") {
		t.Fatalf("not back\n%s", strings.Join(f.screen(), "\n"))
	}
	f.click("×")
	f.see("will be lost")
	f.press(enter)
	f.gone("was closed", "main.go ×")
}

// A client that is started after a crash has the tab again and offers the text.
func TestTheDraftOutlivesACrash(t *testing.T) {
	d := demo()
	f := roaming(t, "", d, api.Dirs{Path: "/work/demo"})
	f.inEditor()
	f.pause()
	saved, err := json.Marshal(f.side)
	if err != nil {
		t.Fatal(err)
	}
	f.client.Close()

	side := &ui.Sidebar{}
	if err := json.Unmarshal(saved, side); err != nil {
		t.Fatal(err)
	}
	next := startWith(t, side, "", 100, 24, d)
	next.see("● main.go", "Unsaved changes are kept as a draft.", "/work/demo/main.go")
	next.click("Edit")
	next.see("Draft found")
	next.click("Restore")
	if got := next.text(); !strings.HasPrefix(got, "Xpackage") {
		t.Errorf("restored %q", got)
	}
	next.press(save)
	next.wantOnDisk(d, mainGo, "Xpackage")
	next.press(esc, esc) // to the folder
	next.see("docs/")
}

// A file is edited in one place at a time, and whatever changes it elsewhere is told before a save.
func TestAFileInTheWindowAndInASpace(t *testing.T) {
	d := demo()
	f := opened(t, 100, 24, d)
	f.server.SetDirs(api.Dirs{Path: "/work/demo"})
	f.open("▯ main.go")
	inSpace := f.file()
	f.window()
	inWindow := f.inEditor()
	f.window()
	f.click("Edit")
	f.see("Back to")
	if inSpace.Editing() || f.file() != inWindow {
		t.Fatal("it is edited twice")
	}

	f.press(save)
	f.press(esc)
	f.window()
	f.refresh()
	f.see("Xpackage main")
	f.click("Edit")
	f.press(tea.Key{Code: 'Z', Text: "Z"})
	f.window()
	f.click("Edit")
	f.gone("Back to")
	if inWindow.Editing() || f.file() != inSpace || !strings.HasPrefix(f.text(), "ZXpackage") {
		t.Fatal("the editor of the space does not show")
	}
	f.press(save)
	f.press(esc) // else it is still being edited there

	// Another client is not held back.
	f.window()
	f.click("Edit")
	f.press(keyX)
	if f.file() != inWindow {
		t.Fatal("the editor of the window does not show")
	}
	f.disk.set(func() { d.files[key(d.root, mainGo)] = text("package other\n") })
	f.press(save)
	f.see("File changed", "It was not saved.", "Overwrite", "Compare")
	f.wantOnDisk(d, mainGo, "package other")
	f.press(esc)
	if got := f.text(); !strings.HasPrefix(got, "XZXpackage") {
		t.Errorf("the editor holds %q", got)
	}
}

func TestSavingWhileTheConnectionBreaksOff(t *testing.T) {
	f := windowAbroad(t)
	file := f.inEditor()
	was := f.servers["one"]
	was.Answer(api.MethodFilesWrite, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
	was.Answer(api.MethodDraftWrite, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
	f.send(tea.KeyPressMsg(save))
	f.see("Saving…")
	was.Close()
	f.until("the new connection", func() bool { return file.client != f.client })
	if got := file.UnsavedText(); !strings.HasPrefix(got, "Xpackage") || file.Unsaved() == ui.WorkNone {
		t.Fatalf("holds %q in state %d", got, file.Unsaved())
	}
	f.client = file.client
	next := f.abroad.servers["one"]
	f.disk.serve(next)
	f.settle()
	f.press(save)
	f.until("the end of the save", func() bool { return file.Unsaved() == ui.WorkNone })
	f.wantOnDisk(f.disk, mainGo, "Xpackage")
}

// The text of a machine that is gone is asked about until the user drops it.
func TestTheMachineOfAFileIsRemoved(t *testing.T) {
	f := windowAbroad(t)
	f.servers["one"].Answer(api.MethodDraftWrite, func(json.RawMessage) (any, string) { return nil, api.CodeInvalid })
	f.inEditor()
	f.pause()
	f.clip = ""
	if _, err := remote.Remove(f.layout, f.ids["one"]); err != nil {
		t.Fatal(err)
	}
	f.until("the question", func() bool { return f.shows("main.go was closed") })
	f.see("/work/demo/main.go are kept", "Copy text", "Discard")
	f.gone("Open again")
	f.client = f.two.client
	f.press(enter)
	if !strings.HasPrefix(f.clip, "Xpackage") {
		t.Errorf("the clipboard has %q", f.clip)
	}
	f.see("main.go was closed")
	f.click("Discard")
	f.gone("main.go was closed", "● one: main.go")
}

// An external editor needs a terminal, so the window has its own.
func TestTheWindowEditsWithoutATerminal(t *testing.T) {
	d := demo()
	d.editing = api.FileEditing{External: true}
	f := roaming(t, "", d, api.Dirs{Path: "/work/demo"})
	f.inEditor()
	if got := f.requests(); slices.Contains(got, api.MethodFilesEdit) {
		t.Errorf("asked %q", got)
	}
}

func TestAFoundLineOpensInTheWindow(t *testing.T) {
	d := demo()
	d.matches = api.FileMatches{Matches: []api.FileMatch{{Path: "docs/guide.md", Kind: api.FileKindFile, Line: 1, Text: "# Guide"}}}
	f := roaming(t, "", d, api.Dirs{Path: "/work/demo"})
	f.press(tea.Key{Code: 'f', Text: "f"})
	f.type_("Guide")
	f.press(enter)
	f.open("guide.md")
	f.see("▯ guide.md", "/work/demo/docs/guide.md")
	if f.file() == nil {
		t.Error("no file shows")
	}
}

func TestSecretsOfAFileInTheWindow(t *testing.T) {
	d := demo()
	d.files[key(d.root, mainGo)] = text("PASSWORD=\n")
	f := roaming(t, "", d, api.Dirs{Path: "/work/demo"})
	f.side.NewSecret = func(secretfill.Options) (string, error) { return strings.Repeat("z", 12), nil }
	f.open("▯ main.go")
	f.click("Edit")
	f.click("Fill values")
	f.press(enter)
	f.is("PASSWORD=<v>\n")
	f.click("Generate")
	f.press(enter)
	f.is("<v>PASSWORD=<v>\n")
}
