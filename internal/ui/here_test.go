package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// desk imitates the dialog of the system.
type desk struct {
	t      *testing.T
	all    []string // as "title|folder"
	starts []string
	answer func(ctx context.Context) ([]string, error)
}

func (a *desk) dialog(ctx context.Context, title string, folder bool, start string) ([]string, error) {
	what := "files"
	if folder {
		what = "folder"
	}
	a.all, a.starts = append(a.all, title+"|"+what), append(a.starts, start)
	return a.answer(ctx)
}

func (a *desk) gives(paths ...string) {
	a.answer = func(context.Context) ([]string, error) { return paths, nil }
}

func (a *desk) was(want ...string) {
	a.t.Helper()
	if !slices.Equal(a.all, want) {
		a.t.Errorf("asked %q, want %q", a.all, want)
	}
	a.all = nil
}

// homeWith is a home folder with these files, those that end with a slash folders.
func homeWith(t *testing.T, names ...string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range names {
		path := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(path, 0o700); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(path, []byte("from "+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

// atDesk is a fleet of a computer with a desktop, which shows the machine one.
func atDesk(t *testing.T) (*fleet, *desk) {
	t.Helper()
	f, a := newFleet(t, "one", "two"), &desk{t: t}
	f.model.side.Here = &Here{Dialog: a.dialog}
	f.goTo("one")
	return f, a
}

// onServer is a fleet of a qcrew that runs on a server, which shows the machine one.
func onServer(t *testing.T) *fleet {
	t.Helper()
	f := newFleet(t, "one")
	f.model.side.Here = &Here{Name: "web-1"}
	f.goTo("one")
	return f
}

func (f *fleet) uploads(marked string, folder bool) {
	f.t.Helper()
	f.host(func(h areaHost) { h.UploadFiles(api.FilesAt{Root: "/srv"}, marked, folder) })
}

func (f *fleet) downloads(paths ...string) {
	f.t.Helper()
	var at []api.FilesAt
	for _, p := range paths {
		at = append(at, api.FilesAt{Root: "/srv", Path: p})
	}
	f.host(func(h areaHost) { h.DownloadFiles(at, tea.PasteMsg{Content: "sent"}) })
}

func holds(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Errorf("%s has %q, want %q: %v", path, got, want, err)
	}
}

func TestUploadWithTheDialogOfTheSystem(t *testing.T) {
	home := homeWith(t, "a, b.txt", "docs/deep/c.txt", "other/d.txt")
	inBubble(t, func(t *testing.T) {
		f, a := atDesk(t)
		a.gives(filepath.Join(home, "a, b.txt"), filepath.Join(home, "other", "d.txt"))
		f.uploads("docs", false)
		a.was("Upload from this computer to one|files")
		f.has("one", map[string]string{"/srv/docs/a, b.txt": "from a, b.txt", "/srv/docs/d.txt": "from other/d.txt"})
		if f.model.hint.text != "2 entries are there" || f.model.pop != nil {
			t.Errorf("hint %q, window %T", f.model.hint.text, f.model.pop)
		}
		f.send(does((*Model).showTransfers))
		f.sees("Upload from this computer to one", true)
		f.sees(transferShow, false)
		f.send(keys("esc")...)

		a.gives(filepath.Join(home, "docs"))
		f.uploads("", true)
		a.was("Upload from this computer to one|folder")
		f.has("one", map[string]string{"/srv/docs/deep/c.txt": "from docs/deep/c.txt"})
		f.has("", map[string]string{"/srv/docs/deep/c.txt": ""})

		a.gives() // canceled
		f.uploads("", false)
		if j := f.job(); f.model.pop != nil || len(f.model.transfers.jobs) != 1 || j.Order.Paths[0] != "docs" {
			t.Errorf("window %T, %+v", f.model.pop, j)
		}
		a.gives(string(filepath.Separator))
		f.uploads("", true)
		if !strings.Contains(f.model.hint.text, "cannot be uploaded") {
			t.Errorf("hint %q", f.model.hint.text)
		}
		f.apart()

		f.goTo("")
		f.host(func(h areaHost) {
			if h.Elsewhere() != "" {
				t.Error("this machine offers an upload from itself")
			}
		})
	})
}

func TestDownloadAndShowInFolder(t *testing.T) {
	home := homeWith(t, "Downloads/a.txt")
	into := filepath.Join(home, "Downloads")
	inBubble(t, func(t *testing.T) {
		f, a := atDesk(t)
		var shown []string
		refused := error(nil)
		f.model.side.Here.Show = func(dir string, names []string) error {
			shown = append(append(shown, dir), names...)
			return refused
		}
		f.disk("one").Add("/srv/a.txt", "new")
		f.disk("one").Add("/srv/b.txt", "b")
		f.areas[len(f.areas)-1].take()
		a.gives(into)
		f.downloads("a.txt", "b.txt")
		a.was("Download from one to this computer|folder")
		if a.starts[0] != into {
			t.Errorf("the dialog starts in %q", a.starts[0])
		}
		f.says(`"a.txt" is there already`, "on this computer.")
		f.sees("Download waits for you", true)
		if got := f.areas[len(f.areas)-1].take(); !slices.Equal(got, []string{"paste sent"}) {
			t.Errorf("the area got %q", got)
		}
		f.presses("Keep both")
		holds(t, filepath.Join(into, "a.txt"), "from Downloads/a.txt")
		holds(t, filepath.Join(into, "a 2.txt"), "new")
		holds(t, filepath.Join(into, "b.txt"), "b")
		if f.model.hint.text != "Saved in ~/Downloads" {
			t.Errorf("hint %q", f.model.hint.text)
		}
		f.send(does((*Model).showTransfers))
		f.sees("Download from one to this computer", true)
		f.on("transfer:" + transferShow)
		if want := []string{into, "a 2.txt", "b.txt"}; !slices.Equal(shown, want) {
			t.Errorf("shows %q, want %q", shown, want)
		}
		refused = errors.New("no")
		f.pass(time.Second)
		f.on("transfer:" + transferShow)
		if !f.model.hint.bad {
			t.Errorf("hint %+v", f.model.hint)
		}
	})
}

// Without a program for the dialog the window of qcrew opens, and nothing says that something is missing.
func TestNoProgramForTheDialog(t *testing.T) {
	homeWith(t, "a.txt")
	inBubble(t, func(t *testing.T) {
		f, a := atDesk(t)
		a.answer = func(context.Context) ([]string, error) { return nil, errors.New("not found") }
		f.uploads("", false)
		a.was("Upload from this computer to one|files")
		f.sees("Upload from this computer to one", true)
		f.sees("□ a.txt", true)
		f.sees("Crew runs on", false)
		if f.model.hint.shows {
			t.Errorf("hint %q", f.model.hint.text)
		}
		f.send(keys("esc")...)
		f.uploads("", false)
		a.was() // it does not try again
		f.sees("□ a.txt", true)
	})
}

// The user goes on while the dialog is open. What is chosen goes to the machine it was opened for.
func TestOneDialogAtATime(t *testing.T) {
	home := homeWith(t, "a.txt")
	inBubble(t, func(t *testing.T) {
		f, a := atDesk(t)
		choose := make(chan struct{})
		a.answer = func(ctx context.Context) ([]string, error) {
			select {
			case <-choose:
				return []string{filepath.Join(home, "a.txt")}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		up := does(func(m *Model) { areaHost{m, 1, m.areas.set}.UploadFiles(api.FilesAt{Root: "/srv"}, "", false) })
		_, answer := f.model.Update(up)
		f.send(up)
		if f.model.hint.text != "The file dialog is open already" {
			t.Errorf("hint %q", f.model.hint.text)
		}
		f.goTo("two")
		close(choose)
		f.run(answer)
		f.settle()
		a.was("Upload from this computer to one|files")
		f.has("one", map[string]string{"/srv/a.txt": "from a.txt"})
		f.has("two", map[string]string{"/srv/a.txt": ""})

		// Nothing is left of an open dialog at the end.
		choose = make(chan struct{})
		f.pass(time.Second)
		f.goTo("one")
		f.model.Update(up)
		f.model.hereNow.close()
		select {
		case <-f.model.hereNow.ended:
		default:
			t.Error("the dialog is still open")
		}
	})
}

func TestUploadWithoutADesktop(t *testing.T) {
	homeWith(t, "a.txt", "b.txt", "docs/deep/c.txt", "docs/d.txt", ".hidden", "with space/", "with/")
	inBubble(t, func(t *testing.T) {
		f := onServer(t)
		f.uploads("into", false)
		f.snapshot("upload_own")
		f.on("choice:1")
		if f.model.hint.text != "Mark a file or a folder first" {
			t.Errorf("hint %q", f.model.hint.text)
		}
		f.pass(time.Second)
		f.clickText("a.txt") // the row of a file marks it
		f.sees("■ a.txt", true)
		f.pass(time.Second)
		f.clickText("a.txt")
		f.sees("■", false)
		f.pass(time.Second)
		f.clickText("a.txt")
		f.pass(time.Second)
		f.clickText("□ docs/") // the box marks a folder, its row opens it
		f.sees("■ docs/", true)
		f.pass(time.Second)
		f.clickText("with/")
		f.pass(time.Second)
		f.clickText("../")
		f.sees("■ docs/", true)
		f.sees("Upload 2 entries", true)

		f.typeText("with sp") // a space goes on a name, or else marks
		f.sees("□ with space/", true)
		f.sees("□ with/", false)
		f.typeText(" ")
		f.sees("■ with space/", true)
		f.snapshot("upload_own_marked")
		f.pass(time.Second)
		f.on("choice:1")
		f.settle()
		f.has("one", map[string]string{"/srv/into/a.txt": "from a.txt", "/srv/into/docs/deep/c.txt": "from docs/deep/c.txt",
			"/srv/into/b.txt": ""})
		f.sees("Upload from", false)
		f.send(does((*Model).showTransfers))
		f.sees("Upload from web-1 to one", true)
	})
}

func TestUploadWithTheKeyboard(t *testing.T) {
	homeWith(t, "docs/a.txt", "docs/b.txt")
	inBubble(t, func(t *testing.T) {
		f := onServer(t)
		f.uploads("", false)
		f.send(keys("enter", "enter", "down", "space", "up", "up", "up", "enter")...) // docs/, a.txt, b.txt, "Upload 2 entries"
		f.settle()
		f.has("one", map[string]string{"/srv/a.txt": "from docs/a.txt", "/srv/b.txt": "from docs/b.txt"})
	})
}

func TestDownloadWithoutADesktop(t *testing.T) {
	home := homeWith(t, "a.txt", "docs/deep/")
	inBubble(t, func(t *testing.T) {
		f := onServer(t)
		f.disk("one").Add("/srv/x.txt", "x")
		f.downloads("x.txt")
		f.snapshot("download_own")
		f.typeText("none")
		f.on("choice:1")
		if f.model.hint.text != "There is no such folder" {
			t.Errorf("hint %q", f.model.hint.text)
		}
		for range "none" {
			f.send(keys("backspace")...)
		}
		f.typeText("do")
		f.send(keys("tab", "down", "down", "enter", "enter")...) // docs/, deep/, "Download into this folder"
		f.settle()
		holds(t, filepath.Join(home, "docs", "deep", "x.txt"), "x")
		if f.model.hint.text != "Saved in ~/docs/deep" {
			t.Errorf("hint %q", f.model.hint.text)
		}
		f.send(does((*Model).showTransfers))
		f.sees("Download from one to web-1", true)
		f.sees(transferShow, false)
		f.apart()
	})
}

func TestUploadThatCannotStart(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, a := atDesk(t)
		f.lose("one", errors.New("no route"))
		f.uploads("", false)
		a.was()
		f.says("Not copied", "There is no connection to one.")
	})
}

func TestLabelsOfTransfers(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		job := func(from, to string, s transfer.State) transfer.Job {
			return transfer.Job{State: s, Entries: 4, EntriesDone: 1, Order: transfer.Order{From: transfer.Place{Machine: from}, To: transfer.Place{Machine: to}}}
		}
		for want, jobs := range map[string][]transfer.Job{
			"Upload 25 %":          {job(hereFiles, "x", transfer.Copying)},
			"Download 25 %":        {job("x", hereFiles, transfer.Copying)},
			"2 copies 25 %":        {job("x", "y", transfer.Copying), job("x", "", transfer.Copying)},
			"2 transfers 25 %":     {job("x", "y", transfer.Copying), job("x", hereFiles, transfer.Copying)},
			"Upload waits for you": {job("x", "y", transfer.Copying), job(hereFiles, "x", transfer.Asking)},
		} {
			f.model.transfers.jobs = jobs
			if got := f.model.transferLabel(); got != want {
				t.Errorf("%q, want %q", got, want)
			}
		}
	})
}
