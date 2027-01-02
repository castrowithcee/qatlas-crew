package files

import (
	"encoding/json"
	"runtime"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// editBig has the editor show big.log, which now starts with an X.
func (f *fixture) editBig(t *testing.T) *File {
	t.Helper()
	f.open("▯ " + bigLog)
	f.see("entry 1 of an invented log")
	f.click("Edit")
	if f.editor() == nil {
		t.Fatalf("no editor\n%s", strings.Join(f.screen(), "\n"))
	}
	f.press(keyX)
	return f.file()
}

func TestEditALargeFile(t *testing.T) {
	onOther := func(t *testing.T) (*fixture, *disk) {
		f := windowAbroad(t)
		f.disk.set(func() {
			big := bigDisk()
			f.disk.folders, f.disk.files = big.folders, big.files
		})
		f.refresh()
		return f.fixture, f.disk
	}
	for name, open := range map[string]func(*testing.T) (*fixture, *disk){
		"in a space": func(t *testing.T) (*fixture, *disk) { d := bigDisk(); return opened(t, 100, 24, d), d },
		"in the window": func(t *testing.T) (*fixture, *disk) {
			d := bigDisk()
			return roaming(t, "", d, api.Dirs{Path: d.root}), d
		},
		"on another machine": onOther,
	} {
		t.Run(name, func(t *testing.T) {
			f, d := open(t)
			was := lines(bigSize)
			file := f.editBig(t)
			f.pause()
			if d.sent != 1 || file.Unsaved() != ui.WorkStored {
				t.Errorf("%d bytes went for the draft, which is in state %d", d.sent, file.Unsaved())
			}
			f.press(save)
			f.see("Saved.")
			f.press(tea.Key{Code: 'Y', Text: "Y"}, save)
			if d.big() != "XY"+was {
				t.Errorf("saved %d bytes, want %d", len(d.big()), len(was)+2)
			}
			for _, w := range d.written {
				if w.Path != bigLog {
					t.Errorf("wrote %q", w.Path)
				}
			}
			f.press(esc)
			f.see("XYentry 1 of an invented log")
			f.refresh()
			d.set(func() { d.files[key(d.root, bigLog)] = text("Z" + was) })
			file.rest = file.rest.AddDate(-1, 0, 0)
			f.refresh()
			f.see("Zentry 1 of an invented log")
		})
	}
}

func TestStopLoadingALargeFile(t *testing.T) {
	for name, stop := range map[string]func(f *fixture){
		"key":   func(f *fixture) { f.send(tea.KeyPressMsg(esc)) },
		"mouse": func(f *fixture) { f.tapOn("Stop") },
	} {
		t.Run(name, func(t *testing.T) {
			d := bigDisk()
			f := opened(t, 100, 24, d)
			f.click(bigLog)
			open := d.shut()
			f.send(tea.KeyPressMsg(enter))
			f.waitFor(t, "the progress", func() bool { return f.shows("Loading 32.0 KiB of 1.2 MiB…") })
			f.see("Stop")
			stop(f)
			f.waitFor(t, "the end", func() bool { return f.shows("Not loaded: you stopped it.") })
			f.gone("Stop", "Loading")
			open()
			f.refresh()
			f.see("Not loaded: you stopped it.")
			f.click("Try again")
			f.see("entry 1 of an invented log")
			f.gone("Not loaded", "Try again")
		})
	}
}

// What shows stays if loading it again does not get through.
func TestStopLoadingALargeFileAgain(t *testing.T) {
	d := bigDisk()
	f := opened(t, 100, 24, d)
	f.open("▯ " + bigLog)
	file := f.file()
	open := d.shut()
	d.set(func() { d.files[key(d.root, bigLog)] = text("new " + d.big()) })
	file.rest = file.rest.AddDate(-1, 0, 0)
	f.send(tickMsg{f.front().beat})
	f.waitFor(t, "the progress", func() bool { return f.shows("Loading 32.0 KiB of 1.2 MiB…") })
	f.see("entry 1 of an invented log")
	f.send(tea.KeyPressMsg(esc))
	f.waitFor(t, "the end", func() bool { return f.shows("The file changed and was not loaded again: you stopped it.") })
	open()
	f.press(tea.Key{Code: 'r', Text: "r"})
	f.see("new entry 1")
	f.gone("not loaded again")
}

func TestStopSavingALargeFile(t *testing.T) {
	d := bigDisk()
	f := opened(t, 100, 24, d)
	was := d.big()
	file := f.editBig(t)
	open := d.shut()
	f.send(tea.KeyPressMsg(save))
	f.waitFor(t, "the progress", func() bool { return f.shows("Saving 0 B of 1.2 MiB…") || f.shows("Saving…") })
	f.send(tea.KeyPressMsg{Code: 'Y', Text: "Y"}) // typing goes on
	f.send(tea.KeyPressMsg(esc))
	f.waitFor(t, "the end", func() bool { return f.shows("Not saved: you stopped it. The file is as it was.") })
	open()
	f.settle()
	if d.big() != was || !strings.HasPrefix(f.text(), "XYentry 1 of") || file.Unsaved() != ui.WorkStored {
		t.Errorf("the editor has %.20q in state %d", f.text(), file.Unsaved())
	}
	f.press(save)
	if d.big() != "XY"+was {
		t.Errorf("then saved %.20q", d.big())
	}
}

func TestLargeFileAndTheConnection(t *testing.T) {
	f := windowAbroad(t)
	big := bigDisk()
	f.disk.set(func() { f.disk.folders, f.disk.files = big.folders, big.files })
	f.refresh()
	was := big.big()
	reconnect := func(file *File) {
		t.Helper()
		f.until("the new connection", func() bool { return file.client != f.client })
		f.client = file.client
		next := f.abroad.servers["one"]
		f.disk.serve(next)
		f.settle()
		f.refresh() // the imitated server had nothing at first
	}

	open := f.disk.shut()
	f.click(bigLog)
	f.send(tea.KeyPressMsg(enter))
	f.waitFor(t, "the progress", func() bool { return f.shows("Loading 32.0 KiB of 1.2 MiB…") })
	file := f.opened[len(f.opened)-1]
	f.servers["one"].Close()
	open()
	reconnect(file)
	f.see("entry 1 of an invented log")

	f.click("Edit")
	f.press(keyX)
	open = f.disk.shut()
	f.send(tea.KeyPressMsg(save))
	f.waitFor(t, "the start", func() bool { return f.shows("of 1.2 MiB…") || f.shows("Saving…") })
	f.abroad.servers["one"].Close()
	open()
	reconnect(file)
	if got := file.UnsavedText(); got != "X"+was || f.disk.big() != was {
		t.Fatalf("holds %.20q, the file %.20q", got, f.disk.big())
	}
	f.press(save)
	if f.disk.big() != "X"+was || file.Unsaved() != ui.WorkNone {
		t.Errorf("saved %.20q, state %d", f.disk.big(), file.Unsaved())
	}
}

// If the connection ends before the answer, the file says whether the text was saved.
func TestASaveThatHasArrived(t *testing.T) {
	f := windowAbroad(t)
	file := f.inEditor()
	f.servers["one"].Around(api.MethodFilesWrite, func(was clienttest.Answer) clienttest.Answer {
		return func(raw json.RawMessage) (any, string) { was(raw); return clienttest.Silent, "" }
	})
	f.send(tea.KeyPressMsg(save))
	f.until("the save", func() bool { return len(f.disk.change) == 0 && f.shows("Saving…") })
	f.client.Call(api.MethodStateGet, nil, func(json.RawMessage, error) {})
	f.servers["one"].Requests()
	f.until("its text", func() bool { return true })
	f.servers["one"].Close()
	f.until("the new connection", func() bool { return file.client != f.client })
	f.client = file.client
	f.disk.serve(f.abroad.servers["one"])
	f.settle()
	f.refresh()
	f.see("Saved.")
	f.gone("Changed on disk")
	if file.Unsaved() != ui.WorkNone || len(f.disk.drafts) != 0 {
		t.Errorf("state %d, drafts %v", file.Unsaved(), f.disk.drafts)
	}
}

func TestLargeFileChangedOnDisk(t *testing.T) {
	d := bigDisk()
	f := opened(t, 100, 24, d)
	was := d.big()
	f.editBig(t)
	f.onDisk(func(d *disk) { d.files[key(d.root, bigLog)] = text(was + "the end\n") })
	open := d.shut()
	f.send(tea.KeyPressMsg(save))
	f.waitFor(t, "the progress", func() bool { return f.shows("Loading the file on disk 32.0 KiB of 1.2 MiB…") })
	f.send(tea.KeyPressMsg(esc))
	f.waitFor(t, "the end", func() bool { return f.shows("The file changed on disk and was not loaded: you stopped it.") })
	open()
	f.refresh()
	f.press(save)
	f.see("File changed", "Compare", "Overwrite")
	f.click("Compare")
	f.see("- entry 1 of an invented log", "+ Xentry 1 of an invented log", "- the end")
	f.press(esc)
	if d.big() != was+"the end\n" {
		t.Error("the file was overwritten")
	}
	f.click("Overwrite")
	if d.big() != "X"+was {
		t.Errorf("saved %.20q", d.big())
	}
}

func TestLargeFileWithSudo(t *testing.T) {
	d := sudoDisk()
	secret := text(lines(bigSize))
	secret.Owner = "root"
	d.files[key(d.root, "secret.conf")] = secret
	f := sudoOn(t, d, 24, api.SudoFiveMinutes, false)
	f.server.Around(api.MethodTextOpen, func(was clienttest.Answer) clienttest.Answer {
		return func(raw json.RawMessage) (any, string) {
			if code := f.sudo.refuse(decode[api.FilesTextOpen](raw).Sudo); code != "" {
				return nil, code
			}
			res, code := was(raw)
			out := res.(api.FileTextOpened)
			out.Sudo = true
			return out, code
		}
	})
	f.server.Around(api.MethodTextSave, func(was clienttest.Answer) clienttest.Answer {
		return func(raw json.RawMessage) (any, string) {
			if code := f.sudo.refuse(decode[api.FilesTextSave](raw).Sudo); code != "" {
				return nil, code
			}
			return was(raw)
		}
	})
	f.open("secret.conf")
	f.enterSecret(typed)
	f.see("entry 1 of an invented log", "Belongs to root.")
	f.click("Edit")
	f.press(keyX)
	f.pause()
	f.press(save)
	f.see("Saved.")
	if got := d.files[key(d.root, "secret.conf")].Text; got != "X"+secret.Text {
		t.Errorf("saved %.20q", got)
	}
	for _, method := range []string{api.MethodDraftWrite, api.MethodDraftPatch} {
		if got := f.sent(method); len(got) != 0 {
			t.Errorf("a draft of what only sudo reads was sent with %s", method)
		}
	}
}

func TestTheDraftOfALargeFileOutlivesACrash(t *testing.T) {
	d := bigDisk()
	f := opened(t, 100, 24, d)
	f.editBig(t)
	f.pause()
	f.client.Close()

	next := opened(t, 100, 24, d)
	next.open("▯ " + bigLog)
	next.see("Unsaved changes are kept as a draft.")
	next.click("Edit")
	next.see("Draft found")
	next.click("Restore")
	if got := next.text(); got != "X"+d.big() {
		t.Errorf("restored %.20q", got)
	}
	next.press(save)
	if got := d.big(); !strings.HasPrefix(got, "Xentry 1 ") || len(d.drafts) != 0 {
		t.Errorf("saved %.20q, drafts left: %d", got, len(d.drafts))
	}
}

// A server that reads only whole texts keeps its limit, and the message offers its update.
func TestLargeFileOnAnOlderServer(t *testing.T) {
	d := bigDisk()
	d.files[key(d.root, "notes.txt")] = text(lines(1<<20 - 1<<10))
	f := opened(t, 100, 24, d, proto.CapFilesText)
	f.open("▯ " + bigLog)
	f.see("Too large to show: 1.2 MiB. This takes a newer qcrew on the server.")
	f.gone("Edit")
	f.click("Update")
	f.see("Update needed", "Opening this file needs a newer version of qcrew.")
	f.press(esc)
	f.click("▱ Files")

	f.open("▯ notes.txt")
	f.click("Edit")
	f.send(tea.PasteMsg{Content: strings.Repeat("y", 4<<10)})
	f.press(save)
	f.see("Update needed", "Saving a text of this size needs a newer version")
	f.press(esc)
	f.see("Not saved: this size takes a newer qcrew on the server.")
}

func TestWhatALargeFileGoesWithout(t *testing.T) {
	d := bigDisk()
	f := opened(t, 100, 24, d)
	f.open("▯ " + bigLog)
	for _, search := range []func(){func() { f.press(ctrl('f')) }, func() { f.click("Search   ") }} {
		f.file().doc.note = ""
		search()
		f.see(`Search is off: the text is too large. "Edit" can search it.`)
	}
	f.press(tea.Key{Code: tea.KeyEnd})
	last := strings.Count(d.big(), "\n")
	f.click("Edit")
	if at, _ := f.editor().editor.Position(); at < last-30 {
		t.Errorf("the editor is at line %d of %d", at, last)
	}
	f.rightClick("invented")
	f.click("Fill values...")
	f.see("Fill values is off: the text is too large to search.")
	f.press(ctrl('f'))
	f.send(tea.PasteMsg{Content: "entry 77 "})
	f.press(enter)
	f.see("entry 77 of an invented log")
}

// Neither closing a tab nor the end of the program leaves something behind.
func TestClosingEndsWhatIsOnItsWay(t *testing.T) {
	d := bigDisk()
	f := opened(t, 100, 24, d)
	open := d.shut()
	f.click(bigLog)
	f.send(tea.KeyPressMsg(enter))
	f.waitFor(t, "the progress", func() bool { return f.shows("Loading 32.0 KiB of 1.2 MiB…") })
	file := f.opened[len(f.opened)-1]
	file.Close()
	open()
	f.waitFor(t, "the end", func() bool {
		stacks := make([]byte, 1<<20)
		stacks = stacks[:runtime.Stack(stacks, true)]
		return len(file.moves) == 0 && !strings.Contains(string(stacks), "client/texts")
	})
	f.settle()
	if len(d.texts) != 0 {
		t.Errorf("the server still holds %d texts", len(d.texts))
	}
	if got := clienttest.Methods(f.server.Requests()); !slices.Contains(got, api.MethodTextClose) {
		t.Errorf("asked %q", got)
	}
}
