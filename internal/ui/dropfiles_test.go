package ui

import (
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
)

// drops gives the text of a terminal to the files in /srv.
func (f *fleet) drops(text, marked string) {
	f.t.Helper()
	f.host(func(h areaHost) { h.DropFiles(api.FilesAt{Root: "/srv"}, marked, text) })
}

func TestDroppingFiles(t *testing.T) {
	home := homeWith(t, "a b.txt", "other/c.txt")
	inBubble(t, func(t *testing.T) {
		f, _ := atDesk(t)
		f.disk("one").Add("/srv/docs", clienttest.Folder)
		one, two := filepath.Join(home, "a b.txt"), filepath.Join(home, "other")
		text := one + "\r" + two

		f.drops(text, "docs")
		f.says("Copy 2 entries?", "a b.txt", "other", "", "Into /srv/docs on one.")
		f.presses("Cancel")
		if len(f.model.transfers.jobs) != 0 {
			t.Fatal("it did not wait for an answer")
		}
		f.drops(`"`+one+`"`, "")
		f.says(`Copy "a b.txt"?`, "Into /srv on one.")
		f.presses("Cancel")

		f.drops(text, "docs")
		f.presses("Copy")
		f.settle()
		f.has("one", map[string]string{"/srv/docs/a b.txt": "from a b.txt", "/srv/docs/other/c.txt": "from other/c.txt"})
		f.apart()
	})
}

func TestDroppedFilesOfAnotherComputer(t *testing.T) {
	home := homeWith(t, "a.txt")
	inBubble(t, func(t *testing.T) {
		f := onServer(t)
		here, gone := filepath.Join(home, "a.txt"), filepath.Join(home, "b.txt")
		for _, text := range []string{gone, here + "\n" + gone} {
			f.drops(text, "")
			f.says("Not copied", "These files are not on web-1, where qcrew runs.",
				"To copy files of the computer you sit at, start qcrew there and add this machine to it.")
			f.send(keys("esc")...)
		}
	})
}

func TestTextThatIsNoDrop(t *testing.T) {
	home := homeWith(t, "a.txt")
	inBubble(t, func(t *testing.T) {
		f, _ := atDesk(t)
		file := filepath.Join(home, "a.txt")
		for _, text := range []string{"some text", "/help", "see " + file, "", "docs/a.txt", "https://example.com/a"} {
			if f.drops(text, ""); f.model.pop != nil {
				t.Errorf("%q opens %T", text, f.model.pop)
			}
		}
		// The user has gone on before the files are found.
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

// On this machine its own server copies, and a folder that is dropped on itself goes beside it.
func TestDroppingOnFilesOfThisMachine(t *testing.T) {
	home := homeWith(t, "docs/a.txt")
	inBubble(t, func(t *testing.T) {
		f, _ := atDesk(t)
		f.goTo("")
		f.host(func(h areaHost) { h.DropFiles(api.FilesAt{Root: home}, "docs", filepath.Join(home, "docs")) })
		f.says(`Copy "docs"?`, "Into "+home+" on this machine.")
		f.presses("Copy")
		f.settle()
		if got := f.job().Order.From.Name; got != "this machine" {
			t.Errorf("it comes from %q", got)
		}
	})
}
