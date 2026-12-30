package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// binOf has the server answer for a trash with a few entries. Its fields change only in answers.
type binOf struct {
	list   []api.TrashEntry
	part   int               // entries per answer, 0 for all
	kept   map[string]string // why an entry stays, by its ID
	beside string            // where a restored entry goes instead
	erased []api.TrashErase
	back   []api.TrashEntryAt
}

func binned(f *fixture) *binOf {
	entry := func(id, name, folder, kind string, ago time.Duration) api.TrashEntry {
		e := api.TrashEntry{TrashEntryAt: api.TrashEntryAt{ID: id}, Name: name, Kind: kind,
			Deleted: f.model.now().Add(-ago).UnixMilli()}
		if folder != "" {
			e.From = folder + name
		}
		return e
	}
	b := &binOf{list: []api.TrashEntry{
		entry("1", "notes.txt", "/home/me/", api.FileKindFile, time.Minute),
		entry("2", "src", "/srv/a/very/long/way/down/to/the/last/folder/of/them/all/", api.FileKindDir, 26*time.Hour),
		entry("3", "odd \x1b[31mname\u202e.sh", "/mnt/lent/", api.FileKindFile, 100*24*time.Hour),
		entry("4", "lost", "", api.FileKindFile, 0),
	}}
	b.list[3].Deleted = 0
	f.server.Answer(api.MethodTrashList, func(raw json.RawMessage) (any, string) {
		var p api.TrashList
		_ = json.Unmarshal(raw, &p)
		out := api.Trash{Entries: b.list[p.Offset:], Total: len(b.list)}
		if b.part > 0 && len(out.Entries) > b.part {
			out.Entries, out.Next = out.Entries[:b.part], p.Offset+b.part
		}
		return out, ""
	})
	take := func(e api.TrashEntryAt, done string) api.TrashOutcome {
		i := slices.IndexFunc(b.list, func(x api.TrashEntry) bool { return x.TrashEntryAt == e })
		if why := b.kept[e.ID]; i < 0 || why != "" {
			return api.TrashOutcome{Status: api.FileKept, Reason: why}
		}
		b.list = slices.Delete(slices.Clone(b.list), i, i+1)
		return api.TrashOutcome{Status: done}
	}
	f.server.Answer(api.MethodTrashRestore, func(raw json.RawMessage) (any, string) {
		var e api.TrashEntryAt
		_ = json.Unmarshal(raw, &e)
		b.back = append(b.back, e)
		out := take(e, api.FileRestored)
		out.Beside = b.beside
		return out, ""
	})
	f.server.Answer(api.MethodTrashErase, func(raw json.RawMessage) (any, string) {
		var p api.TrashErase
		_ = json.Unmarshal(raw, &p)
		b.erased = append(b.erased, p)
		var out api.TrashErased
		for _, e := range p.Entries {
			out.Entries = append(out.Entries, take(e, api.FileGone))
		}
		return out, ""
	})
	return b
}

func (b *binOf) ids() string {
	var out []string
	for _, e := range b.list {
		out = append(out, e.ID)
	}
	return strings.Join(out, " ")
}

func TestTrashWindow(t *testing.T) {
	for name, size := range map[string][2]int{"trash": {wide, 30}, "trash_narrow": {40, 30}} {
		t.Run(name, func(t *testing.T) {
			f := startSide(t, size[0], size[1], &Sidebar{Narrow: func() int { return 50 }}, threeTabs)
			now := f.model.now
			f.model.now = func() time.Time { return now().UTC() }
			binned(f)
			f.model.showTrash()
			f.settle()
			f.snapshot(name)
		})
	}
}

func TestTrashRestores(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	b := binned(f)
	f.model.showTrash()
	f.settle()
	b.kept = map[string]string{"1": "its old place is taken"}
	f.press("enter")
	f.settle()
	f.says("Not restored: notes.txt: its old place is taken")
	b.kept = nil
	f.press("enter")
	f.settle()
	f.says("Restored /home/me/notes.txt")
	if want := (api.TrashEntryAt{ID: "1", From: "/home/me/notes.txt"}); len(b.back) != 2 || b.back[1] != want || b.ids() != "2 3 4" {
		t.Fatalf("%+v leaves %q", b.back, b.ids())
	}
	f.press("enter") // the row is gone, and no other takes its place
	f.settle()
	for range 4 {
		f.press("down")
	}
	f.press("enter") // the trash does not say where this one was
	f.settle()
	if len(b.back) != 2 {
		t.Errorf("%+v", b.back)
	}
}

func TestTrashSaysWhereElseAFileIsRestored(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	binned(f).beside = "/home/me/notes 2.txt"
	f.model.showTrash()
	f.settle()
	f.press("enter")
	f.settle()
	f.says("Restored as /home/me/notes 2.txt, another file has its old place")
}

func TestTrashErasesAfterAQuestion(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	b := binned(f)
	f.model.showTrash()
	f.settle()
	f.press("delete")
	f.asks("Delete for good?")
	f.says("Delete notes.txt from /home/me/ for good?")
	f.press("esc")
	f.asks(trashTitle)
	if len(b.erased) != 0 {
		t.Fatalf("%+v", b.erased)
	}
	f.press("delete")
	f.press("enter")
	f.settle()
	if len(b.erased) != 1 || b.ids() != "2 3 4" {
		t.Fatalf("%+v leaves %q", b.erased, b.ids())
	}
	f.asks(trashTitle)
}

func TestEmptyTakesOnlyWhatTheListHasShown(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	b := binned(f)
	b.part = 3
	f.model.showTrash()
	f.settle()
	since := api.TrashEntry{TrashEntryAt: api.TrashEntryAt{ID: "5", From: "/since"}, Name: "since"}
	b.list = append([]api.TrashEntry{since}, b.list...)
	b.kept = map[string]string{"2": "the system refused it"}
	f.press("ctrl+e")
	f.asks("Empty the trash?")
	f.says("4 entries on this machine are deleted for good.")
	if len(b.erased) != 0 {
		t.Fatalf("%+v", b.erased)
	}
	f.press("enter")
	f.settle()
	if b.ids() != "5 2" {
		t.Errorf("left %q", b.ids())
	}
	f.says("Not deleted: src: the system refused it")
	f.says("since")
}

func TestEmptyGoesInParts(t *testing.T) {
	f := start(t, wide, 30, threeTabs)
	b := binned(f)
	b.list = nil
	for i := range 600 {
		from := fmt.Sprint("/", strings.Repeat("d", 4000), "/", i)
		b.list = append(b.list, api.TrashEntry{TrashEntryAt: api.TrashEntryAt{ID: fmt.Sprint(i), From: from}, Name: fmt.Sprint(i)})
	}
	b.part = 200
	f.model.showTrash()
	f.settle()
	f.press("ctrl+e")
	f.press("enter")
	f.settle()
	if len(b.erased) < 2 || len(b.list) != 0 {
		t.Errorf("%d requests left %d", len(b.erased), len(b.list))
	}
	f.says("The trash of this machine is empty.")
}
