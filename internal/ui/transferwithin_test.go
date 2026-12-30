package ui

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// alone is a fleet that shows the machine one, which holds these files below /srv.
func alone(t *testing.T, files map[string]string) *fleet {
	t.Helper()
	f := newFleet(t, "one", "two")
	f.goTo("one")
	for p, content := range files {
		f.disk("one").Add("/srv/"+p, content)
	}
	f.quiet()
	return f
}

// offers checks what the hint with Undo says, "" for no hint.
func (f *fleet) offers(want string) {
	f.t.Helper()
	got := ""
	if s := f.model.undos.shows; s != nil {
		got = s.said
	}
	if got != want {
		f.t.Errorf("undo is offered for %q, want %q", got, want)
	}
}

func (f *fleet) undoes() {
	f.t.Helper()
	f.host(func(h areaHost) { h.Undo() })
}

func TestCopyWithinAMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := alone(t, map[string]string{"a.txt": "a", "d": clienttest.Folder, "d/b": "b", "sub": clienttest.Folder})
		area := f.opened()
		area.take()
		f.takes("a.txt", "d")
		f.servers["one"].Requests()
		f.pastes("sub")
		f.has("one", map[string]string{"/srv/sub/a.txt": "a", "/srv/sub/d/b": "b", "/srv/a.txt": "a"})
		requests := f.servers["one"].Requests()
		if methods := clienttest.Methods(requests); clienttest.Contents(requests) || !slices.Contains(methods, api.MethodFilesCopy) || len(f.extras) != 0 {
			t.Errorf("contents come here: %q, %d more connections", methods, len(f.extras))
		}
		f.offers("2 entries copied to sub")
		f.snapshot("transfer_undo")
		if got := area.take(); !slices.Equal(got, []string{"files arrived"}) {
			t.Errorf("the area got %q", got)
		}
		f.goTo("two")
		f.sees("2 entries copied to sub on one", true)
		f.goTo("one")
		f.undoes()
		f.has("one", map[string]string{"/srv/sub/a.txt": "", "/srv/sub/d/b": "", "/srv/a.txt": "a"})
		if f.model.undos.note != "Undone" {
			t.Errorf("says %q", f.model.undos.note)
		}

		f.pastes("")
		f.has("one", map[string]string{"/srv/a.txt (2)": "a", "/srv/d (2)/b": "b"})
		f.offers("2 entries copied")
	})
}

func TestNamesThatAreTakenWithinAMachine(t *testing.T) {
	for _, c := range []struct {
		press, a, second, offers string
		state                    transfer.State
	}{
		{"Keep both", "old", "new", "a.txt (2) copied to sub", transfer.Done},
		{"Replace", "new", "", "a.txt copied to sub, replaced files stay gone", transfer.Done},
		{"Skip", "old", "", "", transfer.Done},
		{"Cancel", "old", "", "", transfer.Stopped},
	} {
		t.Run(c.press, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f := alone(t, map[string]string{"a.txt": "new", "sub": clienttest.Folder, "sub/a.txt": "old"})
				f.takes("a.txt")
				f.pastes("sub")
				f.says(`"a.txt" is there already`, "What should happen with it?")
				f.has("one", map[string]string{"/srv/sub/a.txt": "old"})
				f.presses(c.press)
				f.has("one", map[string]string{"/srv/sub/a.txt": c.a, "/srv/sub/a.txt (2)": c.second})
				if f.job().State != c.state || f.model.pop != nil {
					t.Errorf("%+v, window %T", f.job(), f.model.pop)
				}
				f.offers(c.offers)
			})
		})
	}
}

func TestMoveWithinAMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := alone(t, map[string]string{"a.txt": "a", "b.txt": "b", "mnt": clienttest.Folder})
		disk := f.disk("one")
		disk.Refuse("/srv/b.txt", "there is no room left")
		at := []api.FilesAt{{Root: "/srv", Path: "a.txt"}, {Root: "/srv", Path: "b.txt"}}
		f.host(func(h areaHost) { h.MoveFiles(at, api.FilesAt{Root: "/srv", Path: "mnt"}, false) })
		f.has("one", map[string]string{"/srv/mnt/a.txt": "a", "/srv/a.txt": "", "/srv/b.txt": "b"})
		if j := f.job(); !slices.Equal(j.Moved, []transfer.Moved{{From: "a.txt", To: "mnt/a.txt"}}) || j.Trouble != 1 {
			t.Errorf("%+v", j)
		}
		if f.model.hint.text != "Not all could be moved, see Transfers" {
			t.Errorf("hint %q", f.model.hint.text)
		}
		f.offers("a.txt moved to mnt")
		f.send(does((*Model).showTransfers))
		f.sees("b.txt: there is no room left", true)
		disk.Refuse("/srv/b.txt", "")
		f.on("transfer:" + transferRetry)
		f.settle()
		f.has("one", map[string]string{"/srv/mnt/b.txt": "b", "/srv/b.txt": ""})
		f.offers("2 entries moved to mnt")
		if len(f.model.undos.steps) != 1 {
			t.Errorf("%d changes to undo", len(f.model.undos.steps))
		}
		f.undoes()
		f.has("one", map[string]string{"/srv/a.txt": "a", "/srv/b.txt": "b", "/srv/mnt/a.txt": "", "/srv/mnt/b.txt": ""})
	})
}

func TestStoppingWithinAMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := alone(t, map[string]string{"a.txt": "a", "sub": clienttest.Folder})
		release := f.disk("one").Hold()
		defer release()
		f.takes("a.txt")
		f.pastes("sub")
		f.sees("Copy 0 %", true)
		f.send(does((*Model).showTransfers))
		f.on("transfer:" + transferStop)
		f.pass(time.Second)
		if j := f.job(); j.State != transfer.Stopped || f.model.hint.text != "Stopped, nothing half copied is left" {
			t.Errorf("%+v, hint %q", j, f.model.hint.text)
		}
		f.has("one", map[string]string{"/srv/sub/a.txt": ""})
		release()
		f.on("transfer:" + transferRetry)
		f.settle()
		f.has("one", map[string]string{"/srv/sub/a.txt": "a"})
		f.offers("a.txt copied to sub")
	})
}

func TestTheConnectionBreaksOffWithinAMachine(t *testing.T) {
	for _, shown := range []bool{true, false} {
		inBubble(t, func(t *testing.T) {
			f := alone(t, map[string]string{"a.txt": "a", "sub": clienttest.Folder})
			release := f.disk("one").Hold()
			defer release()
			f.takes("a.txt")
			f.pastes("sub")
			if !shown {
				f.goTo("two")
			}
			f.lose("one", errors.New("no route"))
			f.pass(time.Second)
			if j := f.job(); j.State != transfer.Failed || !errors.Is(j.Err, transfer.ErrLost) || len(slices.Collect(maps.Keys(f.model.undos.busy))) != 0 {
				t.Errorf("%+v", j)
			}
			if len(f.model.transfers.within.waiting) != 0 {
				t.Error("a request still waits")
			}
			f.offers("")
			f.send(does((*Model).showTransfers))
			f.on("transfer:" + transferRetry)
			f.says("Not copied", "There is no connection to one.")
		})
	}
}
