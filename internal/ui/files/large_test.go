package files

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// oversized is a folder with files over their limits, given as overview.large names them.
func oversized(revision string, paths ...string) *disk {
	d := newDisk()
	d.folders[key(d.root, "")] = []api.FileEntry{dir("src"), file("huge.go"), file("small.go"),
		file("a_very_long_file_name_that_does_not_fit_into_a_narrow_column.go"), file("docs.md")}
	d.folders[key(d.root, "src")] = []api.FileEntry{file("deep.go")}
	d.marks = map[string]string{"huge.go": api.MarkModified}
	d.large = &api.OverviewLarge{Revision: revision}
	for _, path := range paths {
		d.large.Files++
		d.large.Entries = append(d.large.Entries, api.OverviewLargeEntry{Path: path, Lines: 1240, MaxLines: 500,
			Chars: 100, MaxChars: 20000, Over: []api.OverviewLargeExcess{{Value: 1240, Limit: 500}}})
	}
	return d
}

// warned are the names of the rows with a sign of a warning.
func (f *fixture) warned() (out []string) {
	for _, line := range f.screen() {
		if before, _, ok := strings.Cut(line, "▲"); ok && strings.Contains(before, "▯") {
			words := strings.Fields(before)
			out = append(out, words[len(words)-1])
		}
	}
	return out
}

func TestSignsOfLargeFiles(t *testing.T) {
	long := "a_very_long_file_name_that_does_not_fit_into_a_narrow_column.go"
	for _, width := range []int{40, 100, 160} {
		f := opened(t, width, 20, oversized("1", "huge.go", long, "src/deep.go"))
		f.settle()
		if n := len(f.warned()); n != 2 {
			t.Errorf("%d: %d signs\n%s", width, n, strings.Join(f.screen(), "\n"))
		}
		f.snapshot(fmt.Sprintf("large%d", width))
	}
}

func TestSignsOfLargeFilesInNoneAndOne(t *testing.T) {
	f := opened(t, 100, 20, oversized("1"))
	f.settle()
	if got := f.warned(); got != nil {
		t.Errorf("none: %q", got)
	}
	d := oversized("1", "src/deep.go")
	f = opened(t, 100, 20, d)
	f.open("src")
	if got := f.warned(); !slices.Equal(got, []string{"deep.go"}) {
		t.Errorf("one: %q\n%s", got, strings.Join(f.screen(), "\n"))
	}
	var tip string
	for _, target := range f.front().targets {
		if strings.HasSuffix(target.Tip, "limit 500") {
			tip = target.Tip
		}
	}
	if tip != "1,240 lines, limit 500" {
		t.Errorf("tip %q", tip)
	}
}

func TestSignsOfLargeFilesFollowTheNews(t *testing.T) {
	d := oversized("1", "huge.go")
	f := opened(t, 100, 20, d)
	f.settle()
	sp, _ := f.client.Tab()
	d.large = oversized("2", "huge.go", "small.go").large
	f.server.Large(sp.ID, api.OverviewLargeNews{Revision: "2", Files: 2})
	f.settle()
	if got := f.warned(); len(got) != 2 {
		t.Errorf("after news: %q", got)
	}
	d.large = &api.OverviewLarge{Off: true, Revision: "off"}
	f.server.Large(sp.ID, api.OverviewLargeNews{Revision: "off", Off: true})
	f.settle()
	if got := f.warned(); got != nil {
		t.Errorf("switched off: %q", got)
	}
}

func TestSignsOfLargeFilesStayAway(t *testing.T) {
	off := oversized("off")
	off.large.Off = true
	for name, f := range map[string]*fixture{
		"off": opened(t, 100, 20, off),
		"old": opened(t, 100, 20, oversized("1", "huge.go"), proto.CapLargeFiles),
	} {
		f.settle()
		if got := f.warned(); got != nil {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestSignsOfLargeFilesInTheFilesWindow(t *testing.T) {
	d := oversized("1", "huge.go")
	f := roaming(t, "", d, api.Dirs{Path: d.root})
	f.settle()
	if got := f.warned(); !slices.Equal(got, []string{"huge.go"}) {
		t.Errorf("%q\n%s", got, strings.Join(f.screen(), "\n"))
	}
}
