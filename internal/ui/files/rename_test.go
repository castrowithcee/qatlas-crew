package files

import (
	"encoding/json"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// renames has the server take the names of a request, after refusing with problem.
type renames struct {
	problem string
	asked   []api.FilesRenameMany
}

func renaming(f *fixture, d *disk) *renames {
	r := &renames{}
	f.server.Answer(api.MethodFilesRenameMany, func(raw json.RawMessage) (any, string) {
		d.apply()
		p := decode[api.FilesRenameMany](raw)
		r.asked = append(r.asked, p)
		if r.problem != "" {
			return nil, api.CodeInvalid
		}
		out := api.FilesRenamed{Root: d.rootOf(p.FilesAt), Undo: "u1"}
		for _, e := range p.Entries {
			d.entry(out.Root, e.Path, func(x *api.FileEntry) *api.FileEntry { x.Name = e.Name; return x })
			out.Entries = append(out.Entries, api.EntryRenamed{Path: e.Path, Status: api.FileDoneRenaming, To: e.Name})
		}
		return out, ""
	})
	return r
}

func TestRenamingSeveral(t *testing.T) {
	for name, start := range map[string]func(f *fixture){
		"button": func(f *fixture) { f.click("Rename") },
		"key":    func(f *fixture) { f.press(tea.Key{Code: tea.KeyF2}) },
		"menu":   func(f *fixture) { f.press(keyM); f.choose("Rename") },
	} {
		t.Run(name, func(t *testing.T) {
			f, d := two(t)
			r := renaming(f, d)
			start(f)
			f.see("2 entries", "One name per line", mainGo, "notes.txt", "Cancel", "Nothing is replaced")
			f.press(tea.Key{Code: tea.KeyDown}, tea.Key{Code: tea.KeyEnd, Mod: tea.ModCtrl}, enter)
			f.type_("more")
			f.press(ctrl('s'))
			f.see("2 names are needed, there are 3.")
			if len(r.asked) != 0 {
				t.Fatalf("asked %+v", r.asked)
			}
			for range len("\nmore") {
				f.press(tea.Key{Code: tea.KeyBackspace})
			}
			f.type_(".old")
			r.problem = "taken"
			f.press(ctrl('s'))
			f.see("One name per line", "notes.txt.old", "refused.")
			r.problem = ""
			f.press(ctrl('s'))
			f.gone("One name per line", "selected")
			want := []api.EntryName{{Path: mainGo, Name: mainGo}, {Path: "notes.txt", Name: "notes.txt.old"}}
			if len(r.asked) != 2 || !slices.Equal(r.asked[1].Entries, want) {
				t.Errorf("asked %+v", r.asked)
			}
			f.see("1 entry renamed", "Undo")
		})
	}
}

func TestRenamingSeveralLeavesTheNamesAlone(t *testing.T) {
	f, d := two(t)
	r := renaming(f, d)
	f.press(tea.Key{Code: tea.KeyF2}, ctrl('s'))
	f.gone("One name per line")
	f.see("2 selected")
	f.press(tea.Key{Code: tea.KeyF2})
	f.type_("x")
	f.press(esc)
	f.see("Discard changes?")
	f.click("Discard")
	f.gone("One name per line")
	if len(r.asked) != 0 {
		t.Errorf("asked %+v", r.asked)
	}
}

func TestRenamingSeveralNeedsNamesThatFitALine(t *testing.T) {
	d := demo()
	d.folders[key(d.root, "")] = []api.FileEntry{file("a\tb"), file("c")}
	f := opened(t, 100, 30, d)
	f.ctrlClick(`a\tb`)
	f.ctrlClick("▯ c")
	f.press(tea.Key{Code: tea.KeyF2})
	f.see(`A line cannot hold the name a\tb.`)
	f.gone("One name per line")
}

func TestRenamingSeveralOnAnOlderServer(t *testing.T) {
	f, _ := two(t, proto.CapFilesRenameMany)
	f.press(tea.Key{Code: tea.KeyF2})
	f.see("Update needed")
	f.gone("One name per line")
}

func TestRenameWindowOnScreen(t *testing.T) {
	f, _ := two(t)
	f.press(tea.Key{Code: tea.KeyF2})
	f.snapshot("rename")
}

func TestRenamingSeveralInTheNarrowView(t *testing.T) {
	f := opened(t, 45, 30, demo())
	f.click("Select")
	f.press(tea.Key{Code: tea.KeyEnd}, space, tea.Key{Code: tea.KeyUp}, space)
	f.see("2 selected")
	f.press(tea.Key{Code: tea.KeyF2})
	f.see("2 entries", "Cancel", "Rename")
}
