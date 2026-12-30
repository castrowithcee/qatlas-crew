package ui

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/diffview"
)

func (f *fleet) compares(file bool, paths ...string) {
	f.t.Helper()
	var at []api.FilesAt
	for _, p := range paths {
		at = append(at, api.FilesAt{Root: "/srv", Path: p})
	}
	f.host(func(h areaHost) { h.Compare(at, file) })
}

func TestComparingTwoEntries(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		area := f.opened()
		area.take()
		f.compares(false, "a", "b")
		if f.model.picker != nil {
			t.Error("two entries ask for nothing")
		}
		want := "compare this machine:/srv/a with this machine:/srv/b"
		if got := area.take(); !slices.Contains(got, want) {
			t.Errorf("the area got %q, want %q", got, want)
		}
	})
}

func TestComparingWithAnotherMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one", "two")
		f.servers["one"].SetDirs(folders("/srv/app", "/srv", "web"))
		f.servers["two"].SetDirs(folders("/srv/app", "/srv", "web"))
		area := f.opened()
		area.take()
		f.compares(false, "app")
		f.sees(`Compare "app" with`, true)
		f.sees("Compare with this folder", true)
		f.snapshot("compare_pick")
		f.on("picksend")
		f.settle()
		want := "compare this machine:/srv/app with one:/srv/app"
		if got := area.take(); !slices.Contains(got, want) {
			t.Errorf("the area got %q, want %q", got, want)
		}
	})
}

func TestPickingAFileToCompareWith(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.disk("one").Add("/srv/a.txt", "a")
		f.disk("one").Add("/srv/notes", "n")
		f.disk("one").Add("/srv/sub", clienttest.Folder)
		f.servers["one"].SetDirs(folders("/srv", "/", "sub"))
		area := f.opened()
		area.take()
		f.compares(true, "notes")
		f.sees(`Compare "notes" with`, true)
		f.sees("Compare with this folder", false)
		f.send(keys("enter")...) // the file of the same name is marked
		f.settle()
		want := "compare this machine:/srv/notes with one:/srv/notes"
		if got := area.take(); !slices.Contains(got, want) {
			t.Errorf("the area got %q, want %q", got, want)
		}
	})
}

func TestComparingWithAnOlderServer(t *testing.T) {
	for name, lacks := range map[string]string{"no checksums": proto.CapFileSums, "no readability": proto.CapFilesReadable} {
		t.Run(name, func(t *testing.T) { comparingLacking(t, lacks) })
	}
}

func comparingLacking(t *testing.T, lacks string) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.lacks["one"] = []string{lacks}
		f.servers["one"].Close()
		f.pass(5 * 1e9)
		f.goTo("one")
		area := f.opened()
		area.take()
		f.compares(false, "a", "b")
		f.says(outdatedTitle, "Comparing files needs a newer version of qcrew.")
		if got := area.take(); slices.ContainsFunc(got, func(s string) bool { return len(s) > 7 && s[:7] == "compare" }) {
			t.Errorf("it compared: %q", got)
		}
	})
}

func TestDiffOfComparedFilesGetsItsTab(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.opened()
		f.host(func(h areaHost) { h.ShowDiff(diffview.Compared{Name: "a.txt"}, true) })
		if _, tab := f.model.client.Tab(); tab == nil || tab.Kind != state.KindDiff {
			t.Errorf("shows %+v", tab)
		}
	})
}
