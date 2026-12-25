package ui

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// dropHome is a folder of the machine qcrew runs on, in the way of its system.
func dropHome() string {
	if runtime.GOOS == "windows" {
		return `C:\home`
	}
	return "/home"
}

// drops gives the text of a terminal to the files in /srv, with files of this machine that are there.
func (f *fleet) drops(text, marked string, there ...string) {
	f.t.Helper()
	f.model.exists = func(p string) bool { return slices.Contains(there, p) }
	f.host(func(h areaHost) { h.DropFiles(api.FilesAt{Root: "/srv"}, marked, text) })
}

func TestDroppingFiles(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		home, other := dropHome(), filepath.Join(dropHome(), "other")
		f.disk("").Add(home+"/a b.txt", "a")
		f.disk("").Add(other+"/c.txt", "c")
		f.disk("one").Add("/srv/docs", "")
		f.goTo("one")
		one, two := filepath.Join(home, "a b.txt"), filepath.Join(other, "c.txt")
		text := one + "\r" + two

		f.drops(text, "docs", one, two)
		f.says("Copy 2 entries?", "a b.txt", "c.txt", "Into /srv/docs on one.")
		f.presses("Cancel")
		f.settle()
		if len(f.model.transfers.jobs) != 0 {
			t.Fatal("it did not wait for an answer")
		}
		f.drops(`"`+one+`"`, "", one)
		f.says(`Copy "a b.txt"?`, "Into /srv on one.")
		f.presses("Cancel")

		f.drops(text, "docs", one, two)
		f.presses("Copy")
		f.settle()
		f.has("one", map[string]string{"/srv/docs/a b.txt": "a", "/srv/docs/c.txt": "c"})
		f.apart()
	})
}

func TestDroppedFilesOfAnotherComputer(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.goTo("one")
		file := filepath.Join(dropHome(), "a.txt")
		f.drops(file, "")
		f.says("Not copied", "These files are not on this machine, where this qcrew runs.")
		f.send(keys("esc")...)
		// One of several is enough.
		f.drops(file+"\n"+filepath.Join(dropHome(), "b.txt"), "", file)
		f.says("Not copied")
	})
}

func TestTextThatIsNoDrop(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		file := filepath.Join(dropHome(), "a.txt")
		for _, text := range []string{"some text", "/help", "see " + file, file + " and more", "", "docs/a.txt"} {
			f.drops(text, "", file)
			if d, ok := f.model.pop.(*dialog); ok && !strings.HasPrefix(d.title, "Not copied") {
				t.Errorf("%q asks %q", text, d.title)
			}
			f.model.pop = nil
		}
		// The user has gone on before the files are found.
		f.model.exists = func(string) bool { return true }
		f.send(does(func(m *Model) {
			areaHost{m, 1, m.areas.set}.DropFiles(api.FilesAt{Root: "/srv"}, "", file)
			m.showKeys()
		}))
		f.settle()
		if _, ok := f.model.pop.(*dialog); ok {
			t.Error("the question took the place of another window")
		}
	})
}

func TestDroppingAFolderOnItself(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		if runtime.GOOS == "windows" {
			t.Skip("the folders of the test are those of Unix")
		}
		f.drops("/srv/docs", "docs", "/srv/docs")
		f.says(`Copy "docs"?`, "Into /srv on this machine.")
	})
}
