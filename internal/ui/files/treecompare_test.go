package files

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/diffview"
)

// machine is one with files by their path below its root, "" for a folder.
type machine struct {
	transfer.Side // nil: nothing else is asked of it
	files         map[string]string
	denied        string        // a folder that cannot be listed
	hold          chan struct{} // keeps listings back until it closes
}

func (m machine) kind(p string) string {
	switch content, ok := m.files[p]; {
	case !ok:
		return ""
	case content == "":
		return api.FileKindDir
	}
	return api.FileKindFile
}

func (m machine) Folder(ctx context.Context, p api.FilesList) (api.FileList, error) {
	if m.hold != nil {
		select {
		case <-m.hold:
		case <-ctx.Done():
			return api.FileList{}, ctx.Err()
		}
	}
	if m.denied != "" && p.Path == m.denied {
		return api.FileList{}, errors.New("permission denied")
	}
	out := api.FileList{}
	for name := range m.files {
		if dir := path.Dir(name); dir == p.Path || dir == "." && p.Path == "" {
			out.Entries = append(out.Entries, api.FileEntry{Name: path.Base(name), Kind: m.kind(name), Size: int64(len(m.files[name]))})
		}
	}
	slices.SortFunc(out.Entries, func(a, b api.FileEntry) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (m machine) Sum(_ context.Context, p api.FilesSum) (out api.FileSums, err error) {
	for _, name := range p.Paths {
		out.Sums = append(out.Sums, api.FileSum{Sum: fmt.Sprintf("%x", sha256.Sum256([]byte(m.files[name])))})
	}
	return out, nil
}

func (machine) Readable(_ context.Context, p api.FilesSum) (api.FileSums, error) {
	return api.FileSums{Sums: make([]api.FileSum, len(p.Paths))}, nil
}

func (m machine) Check(_ context.Context, p api.TransferCheck) (out api.TransferNames, err error) {
	for _, name := range p.Names {
		out.Names = append(out.Names, api.TransferName{Kind: m.kind(path.Join(p.Path, name))})
	}
	return out, nil
}

func (m machine) List(_ context.Context, p api.TransferList) (api.TransferListed, error) {
	name := p.Paths[0]
	return api.TransferListed{Entries: []api.TransferEntry{{Kind: m.kind(name), Size: int64(len(m.files[name])), Revision: "r"}}}, nil
}

func (m machine) Read(_ context.Context, p api.TransferRead) (out api.TransferContents, err error) {
	for _, w := range p.Parts {
		all := m.files[w.Path]
		out.Parts = append(out.Parts, api.TransferData{Status: api.TransferDone, Data: []byte(all[w.Offset : w.Offset+int64(w.Size)])})
	}
	return out, nil
}

func (machine) Close() error { return nil }

func placeOf(name, root string, m machine) transfer.Place {
	return transfer.Place{Machine: name, Name: name, At: api.FilesAt{Root: root},
		Open: func(context.Context) (transfer.Side, error) { return m, nil }}
}

// recorder keeps what the area asks of the frame for comparisons.
type recorder struct {
	ui.Host
	shown    []diffview.Compared
	outdated []string
	asked    []string
}

func (r *recorder) Compare(at []api.FilesAt, file bool) {
	var paths []string
	for _, one := range at {
		paths = append(paths, one.Path)
	}
	r.asked = append(r.asked, fmt.Sprint(paths, " ", file))
}

func (r *recorder) ShowDiff(what any, _ bool) {
	if c, ok := what.(diffview.Compared); ok {
		r.shown = append(r.shown, c)
	}
}

func (r *recorder) CompareOutdated(machine string) { r.outdated = append(r.outdated, machine) }

var (
	oldTree = map[string]string{"service.conf": "port 80\nname a\n", "go.mod": "module x\n", "sub": "",
		"sub/only_left.go": "package sub\n", "logo.bin": "\x00\x01"}
	newTree = map[string]string{"service.conf": "port 8080\nname a\n", "go.mod": "module x\n", "sub": "",
		"deploy.log": "done\n", "logo.bin": "\x00\x02\x03"}
)

// comparingFixture compares two places and lets the area take in all of it.
func comparingFixture(t *testing.T, width, height int, left, right transfer.Place) (*fixture, *recorder) {
	t.Helper()
	f := start(t, width, height, newDisk())
	f.listed()
	r := &recorder{Host: f.area.host}
	f.area.host = r
	f.toArea(ui.CompareStarted{Left: left, Right: right})
	f.redraw(width, height)
	return f, r
}

// toArea hands a message to the area and runs what it asks to be run, as the frame does.
func (f *fixture) toArea(msg tea.Msg) {
	cmd, _ := f.area.Update(msg)
	f.runArea(cmd)
}

func (f *fixture) runArea(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			f.runArea(c)
		}
	default:
		f.toArea(msg)
	}
}

// redraw draws anew, which a message that went past the frame does not ask for.
func (f *fixture) redraw(width, height int) { f.send(tea.WindowSizeMsg{Width: width, Height: height}) }

func TestComparisonOnScreen(t *testing.T) {
	for name, size := range map[string][2]int{"compare_wide": {100, 20}, "compare_narrow": {42, 20}} {
		f, _ := comparingFixture(t, size[0], size[1], placeOf("one", "/srv/app", machine{files: oldTree}),
			placeOf("two", "/srv/app", machine{files: newTree, denied: ""}))
		f.see("changes 4", "different 2", "only left 1", "only right 1", "same 1", "≠", "←", "→")
		f.snapshot(name)
	}
}

func TestFiltersOfAComparison(t *testing.T) {
	f, _ := comparingFixture(t, 100, 20, placeOf("one", "/srv/app", machine{files: oldTree}),
		placeOf("two", "/srv/app", machine{files: newTree}))
	f.type_("5")
	f.see("● same 1", "go.mod")
	f.gone("service.conf")
	f.press(tea.Key{Code: tea.KeyRight}, tea.Key{Code: tea.KeyRight})
	f.see("● different 2", "service.conf")
	f.click("only left 1")
	f.see("● only left 1", "only_left.go")
	f.gone("deploy.log")
	f.press(esc)
	f.see("demo")
	if f.area.at.cmp != nil {
		t.Error("back keeps the comparison")
	}
}

func TestUnreadableEntriesAreNamed(t *testing.T) {
	f, _ := comparingFixture(t, 100, 20, placeOf("one", "/srv/app", machine{files: oldTree}),
		placeOf("two", "/srv/app", machine{files: newTree, denied: "sub"}))
	f.see("cannot be read: sub", "?")
}

func TestStoppingAComparison(t *testing.T) {
	hold := make(chan struct{})
	defer close(hold)
	f := start(t, 100, 20, newDisk())
	f.listed()
	cmd, _ := f.area.Update(ui.CompareStarted{Left: placeOf("one", "/a", machine{files: oldTree, hold: hold}),
		Right: placeOf("two", "/a", machine{files: newTree})})
	f.redraw(100, 20)
	f.see("Reading the folders…", "Stop")
	f.type_("x")
	f.runArea(cmd)
	f.redraw(100, 20)
	f.see("Stopped, this is what was found so far.", "Refresh")
	stop := f.area.Close()
	if stop == nil || f.area.at.cmp != nil {
		t.Fatal("closing keeps the comparison")
	}
	stop()
}

// The messages of an area that is away are lost, so it looks again when it comes back.
func TestAComparisonGoesOnAfterTheAreaWasAway(t *testing.T) {
	f := start(t, 100, 20, newDisk())
	f.listed()
	old := placeOf("two", "/a", machine{})
	old.Open = func(context.Context) (transfer.Side, error) { return nil, transfer.ErrOutdated }
	r := &recorder{Host: f.area.host}
	f.area.host = r
	_, _ = f.area.Update(ui.CompareStarted{Left: placeOf("one", "/a", machine{files: oldTree}), Right: old})
	for range 2 {
		f.toArea(ui.AreaShown{Place: f.area.at.space, Tab: f.area.at.tab})
	}
	if !slices.Equal(r.outdated, []string{"two"}) {
		t.Errorf("offered the update of %q", r.outdated)
	}
}

func TestProblemsOfAComparison(t *testing.T) {
	gone := placeOf("two", "/a", machine{})
	gone.Open = func(context.Context) (transfer.Side, error) { return nil, errors.New("no route") }
	f, _ := comparingFixture(t, 100, 20, placeOf("one", "/a", machine{files: oldTree}), gone)
	f.see("Not finished: the connection to two has ended")

	old := placeOf("two", "/a", machine{})
	old.Open = func(context.Context) (transfer.Side, error) { return nil, transfer.ErrOutdated }
	f, r := comparingFixture(t, 100, 20, placeOf("one", "/a", machine{files: oldTree}), old)
	f.see("the server of two cannot compare files yet")
	if !slices.Equal(r.outdated, []string{"two"}) {
		t.Errorf("offered the update of %q", r.outdated)
	}
}

func TestDiffOfAComparison(t *testing.T) {
	f, r := comparingFixture(t, 100, 20, placeOf("one", "/srv/app", machine{files: oldTree}),
		placeOf("two", "/srv/app", machine{files: newTree}))
	f.type_("2") // logo.bin, service.conf
	f.press(enter)
	f.see("Not shown: logo.bin is not a text file.")
	f.press(tea.Key{Code: tea.KeyDown}, enter)
	if len(r.shown) != 1 {
		t.Fatalf("shown %d", len(r.shown))
	}
	d := r.shown[0]
	if d.Left != "one:/srv/app/service.conf" || d.Right != "two:/srv/app/service.conf" || len(d.Diff.Hunks) != 1 ||
		len(d.Diff.Hunks[0].Lines) != 3 {
		t.Errorf("%+v", d)
	}
}

func TestDiffOfTwoFiles(t *testing.T) {
	at := func(name string, m machine, file string) transfer.Place {
		p := placeOf(name, "/srv", m)
		p.At.Path = file
		return p
	}
	big := strings.Repeat("x", 3<<20)
	m := machine{files: map[string]string{"a": "one\n", "b": "three\n", "big": big, "big2": big + "y"}}
	f, r := comparingFixture(t, 100, 20, at("one", m, "a"), at("one", m, "b"))
	f.press(enter)
	if len(r.shown) != 1 || r.shown[0].Left != "one:/srv/a" || r.shown[0].Right != "one:/srv/b" {
		t.Errorf("%+v\n%s", r.shown, strings.Join(f.screen(), "\n"))
	}
	f, _ = comparingFixture(t, 100, 20, at("one", m, "big"), at("one", m, "big2"))
	f.press(enter)
	f.see("too large to show its differences")
}

func TestHunksAroundChanges(t *testing.T) {
	left := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n14\n15\n16\n17\n18\n19\n20\n"
	right := strings.Replace(strings.Replace(left, "2\n", "two\n", 1), "18\n", "eighteen\n", 1)
	d, note := diffOf("n", []byte(left), []byte(right))
	if note != "" || len(d.Hunks) != 2 || d.Hunks[0].OldStart != 1 || d.Hunks[1].OldStart != 15 || d.Hunks[1].NewLines != 6 {
		t.Errorf("%q %+v", note, d.Hunks)
	}
}

func TestAskingToCompare(t *testing.T) {
	d := newDisk()
	d.folders[key(d.root, "")] = []api.FileEntry{dir("docs"), file("a.txt"), file("b.txt")}
	f := start(t, 100, 20, d)
	f.listed()
	r := &recorder{Host: f.area.host}
	f.area.host = r
	f.click("Select")
	f.click("a.txt")
	f.press(space)
	f.click("b.txt")
	f.press(space)
	f.click("Compare with")
	f.press(esc)
	for _, name := range []string{"a.txt", "docs"} {
		x, y := f.at(name)
		f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseRight, X: x, Y: y})
		f.settle()
		f.click("Compare with...")
	}
	want := []string{"[a.txt b.txt] false", "[a.txt] true", "[docs] false"}
	if !slices.Equal(r.asked, want) {
		t.Errorf("asked %q, want %q", r.asked, want)
	}
}
