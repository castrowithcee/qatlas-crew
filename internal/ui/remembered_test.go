package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// restarted is a client that starts with the pinned spaces kept of "one", which
// is not reached for the given reason. It returns the key of its space there.
func restarted(t *testing.T, reason error, kept ...rememberedSpace) (*fleet, state.ID) {
	t.Helper()
	f := fleetStarted(t, false, func(f *fleet, side *Sidebar) {
		all, _, err := (&remote.Watch{Layout: f.layout}).Machines()
		if err != nil || len(all) != 1 {
			t.Fatal(all, err)
		}
		for i := range kept {
			kept[i].Machine = all[0].ID
		}
		side.Remembered = kept
		f.refuse["one"] = reason
	}, "one")
	f.pass(time.Second)
	return f, scopedID(f.id("one"), spaceID)
}

func (f *fleet) name(key state.ID) string {
	for _, p := range f.model.pinnedSpaces(f.model.views()) {
		if p.key() == key {
			return p.space.Name
		}
	}
	return ""
}

func TestRememberedAfterARestart(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, key := restarted(t, errors.New("no route to host"),
			rememberedSpace{ID: spaceID, Name: "kept\x1b[31m"}, rememberedSpace{ID: "sp_99", Name: "more"})
		if got := f.name(key); got != "kept[31m" {
			t.Errorf("name %q", got)
		}
		f.sees("one ○ offline", true)
		f.snapshot("machines_remembered")

		other := scopedID(f.id("one"), "sp_99")
		x, y := f.find("space:" + string(other))
		_, top := f.find("space:" + string(key))
		f.drag(x, y, [2]int{x, y - 1}, [2]int{x, top - 1})
		if got := f.model.side.PinOrder; !slices.Equal(got, []state.ID{other, key}) {
			t.Errorf("order %v", got)
		}
		f.rightClick("space:" + string(key))
		if f.model.pop != nil {
			t.Error("a menu for a space the client does not have")
		}
		f.on("space:" + string(key)) // shows the machine, as far as that goes
		f.settle()
		if f.model.machine.now.ID != f.id("one") {
			t.Fatal("the machine does not show")
		}
		f.on("space:" + string(key))
		f.rightClick("space:" + string(key))
		f.send(does(stepSpace(1)), does(func(m *Model) { m.switchSpace(1) }))
		if got := f.model.numbered("switch_workspace"); len(got) != 3 {
			t.Errorf("numbered %v", got)
		}

		f.send(tea.WindowSizeMsg{Width: 40, Height: 40})
		f.on("switch")
		if !f.surface("sw:space:" + string(key)) {
			t.Error("not in the narrow view")
		}
		f.on("switch")
		f.send(tea.WindowSizeMsg{Width: wide, Height: 24})
		f.on("sidetoggle")
		if !f.surface("space:" + string(key)) {
			t.Error("not in the hidden sidebar")
		}
	})
}

func TestRememberedLeadsToTheLogin(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, key := restarted(t, auth("one"), rememberedSpace{ID: spaceID, Name: "kept"})
		f.on("space:" + string(key))
		f.settle()
		f.sees("Sign in", true)
		if f.model.pop == nil {
			t.Error("no way to sign in")
		}
	})
}

func TestTheServerDecidesAboutRemembered(t *testing.T) {
	pinned := func(s *state.Session) { _ = s.PinSpace(spaceID, true) }
	for name, c := range map[string]struct {
		server func(*state.Session)
		id     state.ID
		want   string // the name kept, "" for none
	}{
		"unchanged": {pinned, spaceID, "on one"},
		"renamed":   {func(s *state.Session) { pinned(s); _ = s.RenameSpace(spaceID, "new") }, spaceID, "new"},
		"unpinned":  {nil, spaceID, ""},
		"deleted":   {nil, "sp_99", ""},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f, _ := restarted(t, errors.New("no route"), rememberedSpace{ID: c.id, Name: "on one"})
				f.changes = map[string]func(*state.Session){"one": c.server}
				delete(f.refuse, "one")
				f.pass(time.Minute)
				var got string
				if r := f.model.side.Remembered; len(r) > 0 {
					got = r[0].Name
				}
				if got != c.want || f.name(scopedID(f.id("one"), c.id)) != c.want {
					t.Errorf("kept %v", f.model.side.Remembered)
				}
			})
		})
	}
}

func TestRememberedOfAMachineThatGoes(t *testing.T) {
	for name, goes := range map[string]func(*fleet) error{
		"removed":      func(f *fleet) error { _, err := remote.Remove(f.layout, "one"); return err },
		"switched off": func(f *fleet) error { _, err := remote.SetEnabled(f.layout, "one", false); return err },
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f, _ := restarted(t, errors.New("no route"), rememberedSpace{ID: spaceID, Name: "kept"})
				if len(f.model.side.Remembered) != 1 {
					t.Fatal("not kept")
				}
				if err := goes(f); err != nil {
					t.Fatal(err)
				}
				f.pass(2 * time.Second)
				if r := f.model.side.Remembered; len(r) != 0 {
					t.Errorf("still kept %v", r)
				}
			})
		})
	}
}

func TestSidebarFileOfBefore(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sidebar.json")
	if err := os.WriteFile(file, []byte(`{"format":1,"data":{"pin_order":["a"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSidebar(file)
	if err != nil || !slices.Equal(s.PinOrder, []state.ID{"a"}) || s.Remembered != nil {
		t.Errorf("read %+v, %v", s, err)
	}
}
