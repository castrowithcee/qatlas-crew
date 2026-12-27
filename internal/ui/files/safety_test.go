package files

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const evil = "\x1b]52;c;ZXZpbA==\x07\x1b[2J\u202e"

// harmless fails if what a terminal gets holds an escape sequence of the
// content.
func (f *fixture) harmless() {
	f.t.Helper()
	own, _ := f.front().area.View(60, 15, true)
	for _, out := range []string{own, f.model.View().Content} {
		for _, bad := range []string{"\x1b]", "\x07", "\x1b[2J", "\u202e"} {
			if strings.Contains(out, bad) {
				f.t.Fatalf("%q reaches the terminal: %q", bad, out)
			}
		}
	}
}

func TestContentCannotActOnTheTerminal(t *testing.T) {
	d := newDisk()
	name := "a" + evil + ".go"
	d.folders[key(d.root, "")] = []api.FileEntry{
		file(name), {Name: "link", Kind: api.FileKindLink, Target: evil},
	}
	d.files[key(d.root, name)] = text("package a // " + evil + "\n")
	d.matches = api.FileMatches{Matches: []api.FileMatch{{Path: name, Line: 1, Text: evil}}}
	f := opened(t, 90, 20, d)
	f.harmless()
	f.open("link ->")
	f.harmless() // the message of a file that is not there
	f.listed()
	f.more("Find text")
	f.type_("a")
	f.press(enter)
	f.harmless()
	f.open(".go:1")
	f.harmless()
	f.see("package a //")
}

func TestNamesTheBrowserCannotHold(t *testing.T) {
	d := newDisk()
	d.folders[key(d.root, "")] = []api.FileEntry{
		file(`a\b`), file("a⧵b"), {Name: "bad\ufffd", Kind: api.FileKindFile, Broken: true},
		{Name: `d\ir`, Kind: api.FileKindDir}, file("fine"),
	}
	f := opened(t, 90, 20, d)
	f.see("a⧵b", "a⧵b (2)", "d⧵ir", "fine")
	f.gone("Could not", "invalid name")
	f.requests()
	f.open("d⧵ir")
	f.see("This name cannot be opened.")
	f.refresh()
	f.see("This name cannot be opened.")
	if got := f.requests(); !slices.Equal(got, []string{api.MethodFilesList}) {
		t.Errorf("asked %v", got)
	}
}

func TestSmallAndNarrow(t *testing.T) {
	d := demo()
	d.matches = api.FileMatches{Matches: []api.FileMatch{{Path: "docs/guide.md", Line: 1, Text: "# Guide"}}}
	f := opened(t, 90, 20, d)
	draw := func(width, height int) string {
		out, _ := f.front().area.View(width, height, true)
		lines := strings.Split(out, "\n")
		if len(lines) > max(height, 1) {
			t.Errorf("%d lines in %d", len(lines), height)
		}
		return out
	}
	for _, size := range [][2]int{{20, 16}, {20, 3}, {1, 1}, {0, 0}} {
		draw(size[0], size[1])
	}
	f.area.View(20, 16, true)
	f.snapshotArea("narrow", 20, 12)
	f.open("main.go")
	draw(20, 4)
	f.listed()
	f.more("Find text")
	f.type_("g")
	f.press(enter)
	draw(20, 4)
}
