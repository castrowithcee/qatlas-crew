package ui

import (
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// filesArea is the area of files, or of one of them.
type filesArea struct {
	testKeeper
	dir   []string
	entry string
	spots []FileSpot
}

func (a *filesArea) ShowDir(dir []string)  { a.dir, a.entry = dir, "" }
func (a *filesArea) MarkEntry(name string) { a.entry = name }
func (a *filesArea) ShowFile(s FileSpot)   { a.spots = append(a.spots, s) }
func (a *filesArea) Editing() bool         { return false }

// withFiles gives each tab and view an area.
func (f *fixture) withFiles() {
	f.model.areas.make = func(c *client.Client, _ *state.Tab) Area { return &filesArea{testKeeper: testKeeper{client: c}} }
}

func pathIn(path, kind string, line int, spans ...api.LinkSpan) api.PanePath {
	return api.PanePath{Path: path, Kind: kind, Line: line, Spans: spans}
}

func on(row, start, end int) api.LinkSpan { return api.LinkSpan{Row: row, Start: start, End: end} }

// givePaths sets the paths of the screen that a pane shows.
func (f *fixture) givePaths(id state.ID, paths ...api.PanePath) {
	out := api.PanePaths{Revision: f.client.Screen(id).Revision, Paths: paths}
	f.server.Answer(api.MethodPanePaths, func(json.RawMessage) (any, string) { return out, "" })
}

// settled lets the output of all panes rest for long enough.
func (f *fixture) settled() {
	f.clock.advance(pathsRest)
	f.send(pathsMsg{})
	f.settle()
}

// accented are the cells of the first pane that have the accent color, as underlined.
func (f *fixture) accented() (out []string) {
	f.settle()
	c := newCanvas(f.model.width, f.model.height, f.model.method)
	c.profile = f.model.colors.profile
	f.model.draw(c)
	accent := c.reduce(look.Current().Accent.Fg)
	t := f.model.tiles(f.model.layout())[0]
	for y := range t.inner.Height {
		for x := range t.inner.Width {
			if c.CellAt(t.inner.X+x, t.inner.Y+y).Style.Fg == accent {
				out = append(out, fmt.Sprintf("%d,%d", x, y))
			}
		}
	}
	return out
}

func (f *fixture) wantAccented(what string, want []string) {
	f.t.Helper()
	if got := f.accented(); !slices.Equal(got, want) {
		f.t.Errorf("%s: colored %q, want %q", what, got, want)
	}
}

func (f *fixture) clickCell(button tea.MouseButton, mod tea.KeyMod, col, row int) {
	t := f.model.tiles(f.model.layout())[0]
	x, y := t.inner.X+col, t.inner.Y+row
	f.send(tea.MouseClickMsg{Button: button, Mod: mod, X: x, Y: y}, tea.MouseReleaseMsg{Button: button, Mod: mod, X: x, Y: y})
	f.settle()
}

func (f *fixture) ctrlClick(col, row int) { f.clickCell(tea.MouseLeft, tea.ModCtrl, col, row) }

// asked are the requests, without those that only read.
func (f *fixture) asked() []string {
	f.t.Helper()
	return slices.DeleteFunc(f.requests(), func(r string) bool {
		return strings.HasPrefix(r, "pane.paths") || strings.HasPrefix(r, "pane.link_at") || strings.HasPrefix(r, "dir.")
	})
}

func (f *fixture) wantAsked(want ...string) {
	f.t.Helper()
	if got := f.asked(); !slices.Equal(got, want) {
		f.t.Errorf("asked\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

const agentLine = "● Read(src/a.go:12) and /etc/hosts in src"

// naming shows a program with paths. "/work" is the folder of the space.
func naming(t *testing.T, change func(*proto.Screen), lacks ...string) (*fixture, state.ID) {
	t.Helper()
	f := startSide(t, wide, 24, &Sidebar{Narrow: func() int { return 0 }}, onePane, lacks...)
	f.withFiles()
	id := f.client.Focused()
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Dir: "/work"})
	f.show(id, change, agentLine)
	f.givePaths(id, pathIn("/work/src/a.go", api.FileKindFile, 12, on(0, 7, 17)), pathIn("/etc/hosts", api.FileKindFile, 0, on(0, 24, 33)),
		pathIn("/work/src", api.FileKindDir, 0, on(0, 38, 40)))
	return f, id
}

func usesMouse(s *proto.Screen) { s.Mouse = proto.MouseMotion }

func TestPathsAreColoredOnceTheOutputRests(t *testing.T) {
	f, id := naming(t, usesMouse)
	all := slices.Concat(cellsOf(0, 7, 17), cellsOf(0, 24, 33), cellsOf(0, 38, 40))
	f.wantAccented("at first", nil)
	f.settled()
	f.wantAccented("at rest", all)
	f.snapshot("terminal_paths")

	// Something else on the screen changes, as the sign of a program that works.
	f.show(id, usesMouse, "○"+strings.TrimPrefix(agentLine, "●"), "working")
	f.wantAccented("beside other output", all)
	f.show(id, usesMouse, strings.TrimSuffix(agentLine, "src")+"src2")
	f.wantAccented("where one goes on", all[:21])
	f.show(id, usesMouse, "more", agentLine)
	f.wantAccented("scrolled", nil)
	f.givePaths(id, pathIn("/etc/hosts", api.FileKindFile, 0, on(1, 24, 33)))
	f.settled()
	f.wantAccented("at rest again", cellsOf(1, 24, 33))
}

func TestPathsKeepWhatAProgramMarks(t *testing.T) {
	f, _ := naming(t, func(s *proto.Screen) {
		s.Cells[7].Attrs |= proto.AttrInverse
		s.Selection = proto.Selection{Active: true, StartX: 8, EndX: 9}
		s.Cells[10].Bg = proto.Color{Kind: proto.ColorRGB, A: 0x20, B: 0x20, C: 0x20}
		s.Cells[11].Bg = proto.Color{Kind: proto.ColorIndexed, A: 6}
	})
	f.settled()
	if got := f.accented(); slices.Contains(got, "7,0") || slices.Contains(got, "8,0") || slices.Contains(got, "11,0") ||
		!slices.Contains(got, "10,0") || !slices.Contains(got, "12,0") {
		t.Errorf("colored %q", got)
	}
	if got := f.underlined(); !slices.Equal(got, []string{"11,0"}) {
		t.Errorf("underlined %q", got)
	}
}

// questions counts those for paths since the last call.
func (f *fixture) questions() (n int) {
	for _, r := range f.server.Requests() {
		if r.Method == api.MethodPanePaths {
			n++
		}
	}
	return n
}

// prints has the pane show what lines makes for each of 40 screens, ten a second.
func (f *fixture) prints(id state.ID, lines func(i int) []string) {
	for i := range 40 {
		f.show(id, nil, lines(i)...)
		f.clock.advance(100 * time.Millisecond)
		f.send(pathsMsg{})
		f.settle()
	}
}

// working is a program with something at its end that never rests.
func working(i int) []string { return []string{agentLine, fmt.Sprint(i)} }

func TestOneQuestionForATerminalAtATime(t *testing.T) {
	f, id := naming(t, nil)
	f.server.Answer(api.MethodPanePaths, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
	asked := 0
	f.prints(id, func(i int) []string { asked += f.questions(); return working(i) })
	if asked += f.questions(); asked != 1 {
		t.Errorf("%d questions while none was answered", asked)
	}
	for range 3 {
		f.ctrlClick(9, 0)
		f.clickCell(tea.MouseRight, 0, 9, 0)
	}
	if n := f.questions(); n != 0 {
		t.Errorf("%d more questions by clicks", n)
	}
}

func TestQuestionsDuringOutput(t *testing.T) {
	f, id := naming(t, nil)
	f.server.Answer(api.MethodPanePaths, func(json.RawMessage) (any, string) { return api.PanePaths{Revision: 1}, "" })
	f.prints(id, working)
	if n := f.questions(); n < 2 || n > 4 {
		t.Errorf("%d questions in 4 seconds", n)
	}
	f.prints(id, func(i int) []string { // output that runs through
		return []string{fmt.Sprint(agentLine, i), fmt.Sprint("more", i), fmt.Sprint("and more", i)}
	})
	if n := f.questions(); n != 0 {
		t.Errorf("%d questions while all of the screen changes", n)
	}
	for range 6 {
		f.settled()
	}
	if n := f.questions(); n == 0 || n > pathsTries+1 {
		t.Errorf("%d questions at rest", n)
	}
}

func TestCtrlClickOpensAPath(t *testing.T) {
	for name, change := range map[string]func(*proto.Screen){"shell": nil, "program with mouse": usesMouse} {
		for _, known := range []bool{false, true} {
			t.Run(fmt.Sprint(name, known), func(t *testing.T) {
				f, id := naming(t, change)
				if known {
					f.settled()
				}
				sp := f.client.Spaces()[0].ID
				open := fmt.Sprintf(`tab.open {"kind":"file","space":%q,"dir":"/work","path":"src/a.go","stack":%q,"focus":true}`, sp, f.client.Stack())
				f.ctrlClick(9, 0)
				f.wantAsked(open)
				_, tab := f.client.Tab()
				if tab.Kind != state.KindFile || tab.Content().File() != "/work/src/a.go" {
					t.Fatalf("shows %+v", tab)
				}
				a := f.model.activeArea().Area.(*filesArea)
				if !slices.Equal(a.spots, []FileSpot{{Line: 12}}) {
					t.Errorf("at %+v", a.spots)
				}

				f.model.focusPane(id)
				f.settle()
				f.requests()
				f.ctrlClick(26, 0)
				f.wantAsked(strings.NewReplacer("/work", "/etc", "src/a.go", "hosts").Replace(open))

				f.model.focusPane(id)
				f.settle()
				f.requests()
				f.ctrlClick(38, 0)
				f.wantAsked()
				if a := f.model.files.front(); !f.model.inFiles() || folderOf(a.folder()) != "/work/src" {
					t.Error("the Files window does not show the folder")
				}
			})
		}
	}
}

// The way of a click that finds no path stays that of the program.
func TestOtherClicksStayWithTheProgram(t *testing.T) {
	f, id := naming(t, usesMouse)
	f.settled()
	f.requests()
	for what, click := range map[string]func(){
		"no Ctrl": func() { f.clickCell(tea.MouseLeft, 0, 9, 0) },
		"no path": func() { f.ctrlClick(1, 0) },
	} {
		click()
		if got := f.asked(); len(got) != 2 || !strings.HasPrefix(got[0], "pane.mouse") {
			t.Errorf("%s: %q", what, got)
		}
	}
	// A terminal may keep the press for itself.
	tile := f.model.tiles(f.model.layout())[0]
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, Mod: tea.ModCtrl, X: tile.inner.X + 9, Y: tile.inner.Y})
	f.wantAsked()
	if f.client.Focused() != id {
		t.Error("something opened")
	}
}

// What was clicked counts, not what is there when the answer comes.
func TestOutputWhileAPathIsAskedFor(t *testing.T) {
	const gone = "a.go b.go c.go d.go e.go f.go g.go h.go"
	for name, tc := range map[string]struct {
		later uint64 // the revision of the answer after that of the click
		opens bool
	}{"of the screen clicked": {0, true}, "of the next one": {1, false}} {
		t.Run(name, func(t *testing.T) {
			f, id := naming(t, nil)
			f.server.Answer(api.MethodPanePaths, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
			f.ctrlClick(9, 0)
			p, at := f.model.pathsOf(id), f.client.Screen(id).Revision
			f.show(id, nil, gone)
			p.answer = &api.PanePaths{Revision: at + tc.later, Paths: []api.PanePath{pathIn("/work/src/a.go", api.FileKindFile, 0, on(0, 7, 17))}}
			f.model.takePaths(id, p)
			f.settle()
			_, tab := f.client.Tab()
			if got := tab.Kind == state.KindFile; got != tc.opens {
				t.Errorf("opened %v", got)
			}
		})
	}
}

func TestAnAnswerWaitsForItsScreen(t *testing.T) {
	f, id := naming(t, nil)
	next := f.client.Screen(id).Revision + 1
	f.server.Answer(api.MethodPanePaths, func(json.RawMessage) (any, string) {
		return api.PanePaths{Revision: next, Paths: []api.PanePath{pathIn("/work/b.go", api.FileKindFile, 0, on(0, 0, 3))}}, ""
	})
	f.settled()
	f.wantAccented("before", nil)
	f.show(id, nil, "b.go")
	f.wantAccented("after", cellsOf(0, 0, 3))
	f.show(id, nil, "c.go")
	f.wantAccented("changed", nil)

	// One that never comes does not hold back the mouse.
	never := next + 100
	f.server.Answer(api.MethodPanePaths, func(json.RawMessage) (any, string) { return api.PanePaths{Revision: never}, "" })
	f.ctrlClick(2, 0)
	if f.model.link == nil {
		t.Fatal("the click does not wait")
	}
	f.clock.advance(pathsMost)
	f.server.Answer(api.MethodPanePaths, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
	f.send(pathsMsg{})
	if f.model.link != nil {
		t.Error("the click still waits")
	}
}

func TestPathsThatMayBeMissing(t *testing.T) {
	f, id := naming(t, nil)
	f.settled()
	all := f.accented()
	f.show(id, nil, agentLine, "more")
	out := api.PanePaths{Revision: f.client.Screen(id).Revision, Partial: true}
	f.server.Answer(api.MethodPanePaths, func(json.RawMessage) (any, string) { return out, "" })
	f.requests()
	for range 6 {
		f.settled()
	}
	f.wantAccented("partly", all)
	if got := f.requests(); len(got) != pathsTries+1 {
		t.Errorf("asked %q", got)
	}
}

func TestMenuOfAPath(t *testing.T) {
	f, id := naming(t, nil)
	f.clickCell(tea.MouseRight, 0, 9, 0)
	rest := []string{"Save as snippet", "Snippets", "Rename pane", "Split right", "Split left", "Split up", "Split down",
		"Move to…", "Last group", "Clear screen", "Send right-clicks to pane", "Close pane"}
	f.wantEntries(append([]string{"Open", "Show in Files", "Copy path", "Copy folder path"}, rest...)...)
	f.wantTableIcons()
	f.snapshot("menu_path")
	f.choose("Copy path")
	if !slices.Equal(f.copies, []string{"/work/src/a.go"}) {
		t.Errorf("copied %q", f.copies)
	}
	f.clickCell(tea.MouseRight, 0, 1, 0) // no path
	f.wantEntries(append([]string{"Copy path"}, rest...)...)
	f.press("esc")

	f.clickCell(tea.MouseRight, 0, 9, 0)
	f.requests()
	f.choose("Open")
	if got := f.asked(); len(got) != 1 || !strings.Contains(got[0], `"dir":"/work","path":"src/a.go"`) {
		t.Errorf("asked %q", got)
	}
	f.model.focusPane(id)
	f.settle()

	f.clickCell(tea.MouseRight, 0, 9, 0)
	f.choose("Show in Files")
	f.settle()
	a := f.model.activeArea()
	if files := a.Area.(*filesArea); f.model.inFiles() || a.Kind != state.KindFiles || !slices.Equal(files.dir, []string{"src"}) || files.entry != "src/a.go" {
		t.Errorf("shows %+v %+v", a.Content, a.Area)
	}
	f.model.focusPane(id)
	f.settle()

	f.clickCell(tea.MouseRight, 0, 24, 0) // outside of the project
	f.choose("Show in Files")
	f.settle()
	a = f.model.files.front()
	if !f.model.inFiles() || folderOf(a.folder()) != "/etc" || a.Area.(*filesArea).entry != "hosts" {
		t.Error("the Files window does not show the file in its folder")
	}
}

func TestAMenuDoesNotWaitForASlowServer(t *testing.T) {
	f, _ := naming(t, nil)
	f.server.Answer(api.MethodPanePaths, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
	var late []tea.Msg
	f.model.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		if d == menuWait {
			late = append(late, fn(time.Time{}))
		}
		return nil
	}
	f.clickCell(tea.MouseRight, 0, 9, 0)
	if f.wantEntries(); len(late) != 1 {
		t.Fatalf("%d waits", len(late))
	}
	f.send(late...)
	if got := f.entries(); len(got) == 0 || got[0] != "Copy path" {
		t.Errorf("menu %q", got)
	}
	f.press("esc")
	f.send(late...)
	f.wantEntries()
}

func TestRightClickForTheProgramStaysOne(t *testing.T) {
	f, id := naming(t, usesMouse)
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Dir: "/work", PassRight: true})
	f.settled()
	f.requests()
	f.clickCell(tea.MouseRight, 0, 9, 0)
	f.wantEntries()
	if got := f.asked(); len(got) != 2 {
		t.Errorf("the program got %q", got)
	}
}

func TestATerminalThatOpensLinksItself(t *testing.T) {
	f, id := naming(t, usesMouse)
	f.send(tea.TerminalVersionMsg{Name: "xterm.js(6.0.0)"})
	if left := runtime.GOOS != "darwin"; f.model.paths.left != left {
		t.Errorf("left to the terminal: %t, want %t", !left, left)
	}
	f.model.paths.left = true
	f.model.open = func(url string) error { t.Errorf("opened %q", url); return nil }
	f.ctrlClick(9, 0)
	f.wantAsked()
	f.server.Link("https://example.invalid/x")
	f.ctrlClick(1, 0)
	f.wantAsked()
	f.clickCell(tea.MouseRight, 0, 9, 0)
	f.choose("Open")
	if got := f.asked(); len(got) != 1 || f.client.Focused() == id {
		t.Errorf("asked %q", got)
	}
	for _, tc := range []struct {
		goos, program, version string
		want                   bool
	}{
		{"linux", "vscode", "", true}, {"windows", "vscode", "", true}, {"darwin", "vscode", "", false},
		{"linux", "", "xterm.js(5.5.0)", true}, {"linux", "tmux", "tmux 3.5a", false}, {"windows", "", "", false},
	} {
		if got := leavesLinks(tc.goos, tc.program, tc.version); got != tc.want {
			t.Errorf("%+v: %v", tc, got)
		}
	}
}

func TestLinksToFiles(t *testing.T) {
	const url = "file://host.invalid/work/a%20b"
	link := func(s *proto.Screen) {
		for i := range 3 {
			s.Cells[i].Link = url
		}
	}
	f, id := naming(t, nil)
	f.show(id, link, "a b")
	f.givePaths(id, pathIn("/work/a b", api.FileKindFile, 3, on(0, 0, 2)))
	f.settled()
	if got := f.model.View().Content; strings.Contains(got, url) {
		t.Error("the terminal gets the link")
	}
	f.wantAccented("the link", cellsOf(0, 0, 2))
	f.point(1, 0, tea.ModCtrl)
	if got := f.underlined(); !slices.Equal(got, cellsOf(0, 0, 2)) {
		t.Errorf("underlined %q", got)
	}
	f.requests()
	f.ctrlClick(1, 0)
	if _, tab := f.client.Tab(); tab.Kind != state.KindFile || tab.Content().File() != "/work/a b" {
		t.Errorf("shows %+v", tab)
	}
}

func TestAnOlderServerFindsNoPaths(t *testing.T) {
	f, id := naming(t, usesMouse, proto.CapPanePaths)
	f.settled()
	f.wantAccented("anything", nil)
	f.ctrlClick(9, 0)
	f.clickCell(tea.MouseRight, 0, 9, 0)
	if got := f.entries(); len(got) == 0 || got[0] != "Copy path" {
		t.Errorf("menu %q", got)
	}
	for _, r := range f.requests() {
		if strings.HasPrefix(r, "pane.paths") {
			t.Error("the server was asked")
		}
	}
	f.press("esc")
	f.show(id, func(s *proto.Screen) { s.Cells[0].Link = "file:///a" }, "a")
	if !strings.Contains(f.model.View().Content, "file:///a") {
		t.Error("the terminal does not get the link")
	}
}

func TestPathsOfAMirrorAreThoseOfItsPane(t *testing.T) {
	b := newBeside(t)
	b.withFiles()
	b.openMirror()
	b.show(b.pane, nil, "x.go y.go")
	b.givePaths(b.pane, pathIn("/there/x.go", api.FileKindFile, 5, on(0, 0, 3)), pathIn("/work/y.go", api.FileKindFile, 0, on(0, 5, 8)))
	b.model.selectTab(b.own.ID)
	b.settle()
	b.model.openPath(b.pane, pathIn("/there/x.go", api.FileKindFile, 5))
	b.settle()
	sp, tab := b.client.Tab()
	if sp.Name != "here" || tab.Content().File() != "/there/x.go" || b.model.activeArea().from != b.mirrorTab {
		t.Errorf("shows %+v in %s", tab, sp.Name)
	}
	b.model.showPath(b.pane, pathIn("/there/x.go", api.FileKindFile, 5))
	b.settle()
	if a := b.model.activeArea(); a.Kind != state.KindFiles || a.Dir != "/there" || a.Area.(*filesArea).entry != "x.go" {
		t.Errorf("shows %+v", a.Content)
	}
}

func TestPathsBelongToTheMachineOfThePane(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.withHomes()
		f.withFiles()
		f.clickOn("files") // the window has a tab of this machine
		f.model.closeFiles()
		f.send(does(func(m *Model) { m.showMachine(f.id("one"), destination{}) }))
		f.settle()
		if f.model.client.Client == f.client || f.model.machine.now.ID != f.id("one") {
			t.Fatal("not on the other machine")
		}
		f.send(does(func(m *Model) { m.openPath(m.client.Focused(), pathIn("/srv/app", api.FileKindDir, 0)) }))
		f.settle()
		f.shown("one", "/srv/app")
	})
}

func TestPathsOfAnyMachine(t *testing.T) {
	for _, tc := range []struct{ folder, path, below, above, name string }{
		{"/work", "/work/src/a.go", "src/a.go", "/work/src", "a.go"},
		{"/work", "/workshop/a.go", "", "/workshop", "a.go"},
		{"/", "/a.go", "a.go", "/", "a.go"},
		{"/work", "/work", "", "/", "work"},
		{"", "/a", "", "/", "a"},
		{"/work", "/", "", "/", ""},
		{`C:\Work`, `c:\work\src\a.go`, "src/a.go", `c:\work\src`, "a.go"},
		{`C:\`, `C:\a.go`, "a.go", `C:\`, "a.go"},
		{`C:\work`, `D:\work\a.go`, "", `D:\work`, "a.go"},
	} {
		below, ok := pathBelow(tc.folder, tc.path)
		if above, name := splitPath(tc.path); below != tc.below || ok != (below != "") || above != tc.above || name != tc.name {
			t.Errorf("%q in %q: %q, %q %q", tc.path, tc.folder, below, above, name)
		}
	}
}
