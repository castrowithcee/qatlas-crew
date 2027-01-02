package files

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// engine imitates the search of the server. Each read of job n gets the next answer of found(n), the read after the
// last one gets none, as while a search goes on.
type engine struct {
	mu     sync.Mutex
	starts []api.FileSearchStart
	ends   []string
	found  func(job int) []api.FileSearch
	live   func(since int) api.FileSearch // answers every read instead
	refuse string                         // the code of a start
	reads  map[string]int
}

func (e *engine) serve(s *clienttest.Server) {
	s.Answer(api.MethodFilesSearchStart, func(raw json.RawMessage) (any, string) {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.starts = append(e.starts, decode[api.FileSearchStart](raw))
		if e.refuse != "" {
			return nil, e.refuse
		}
		return api.FileSearchStarted{Job: strconv.Itoa(len(e.starts))}, ""
	})
	s.Answer(api.MethodFilesSearchRead, func(raw json.RawMessage) (any, string) {
		e.mu.Lock()
		defer e.mu.Unlock()
		read := decode[api.FileSearchRead](raw)
		if e.live != nil {
			return e.live(read.Since), ""
		}
		job := read.Job
		n, _ := strconv.Atoi(job)
		all := e.found(n)
		if e.reads == nil {
			e.reads = map[string]int{}
		}
		i := e.reads[job]
		e.reads[job]++
		if i >= len(all) {
			return clienttest.Silent, ""
		}
		return all[i], ""
	})
	s.Answer(api.MethodFilesSearchEnd, func(raw json.RawMessage) (any, string) {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.ends = append(e.ends, decode[api.FileSearchRef](raw).Job)
		return nil, ""
	})
}

func (e *engine) started() []api.FileSearchStart {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.starts)
}

func (e *engine) ended(job string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Contains(e.ends, job)
}

func hitOf(path string) api.FileSearchHit {
	return api.FileSearchHit{Root: "/work/demo", Path: path, Kind: api.FileKindFile}
}

func lineOf(path string, line int64, text string) api.FileSearchHit {
	h := hitOf(path)
	h.Line, h.Text, h.Marks = line, text, [][2]int{{strings.Index(text, "needle"), strings.Index(text, "needle") + 6}}
	return h
}

// one is a search that is done at once.
func one(res api.FileSearch) func(int) []api.FileSearch {
	res.Done, res.Total, res.Next = true, len(res.Hits), len(res.Hits)
	return func(int) []api.FileSearch { return []api.FileSearch{res} }
}

// running is a search that has found hits and goes on.
func running(hits ...api.FileSearchHit) func(int) []api.FileSearch {
	return func(int) []api.FileSearch {
		return []api.FileSearch{{Hits: hits, Total: len(hits), Next: len(hits)}}
	}
}

func background(t *testing.T, width, height int, e *engine) *fixture {
	t.Helper()
	d := demo()
	d.background = true
	f := opened(t, width, height, d)
	e.serve(f.server)
	return f
}

// quick presses keys without waiting for the answers, which a running search never gets all of.
func (f *fixture) quick(keys ...tea.Key) {
	for _, k := range keys {
		f.send(tea.KeyPressMsg(k), tea.KeyReleaseMsg(k))
	}
}

func (f *fixture) types(s string) {
	for _, r := range s {
		f.quick(tea.Key{Code: r, Text: string(r)})
	}
}

// until waits for a screen or a request of a search that runs.
func (f *fixture) until(what string, so func() bool) {
	f.t.Helper()
	f.awaits(what, so)
}

func (f *fixture) shown(want string) {
	f.t.Helper()
	f.until(want, func() bool { return f.shows(want) })
}

func TestFindAllScopesAndKinds(t *testing.T) {
	for name, tt := range map[string]struct{ machine, content bool }{
		"names here": {false, false}, "names everywhere": {true, false},
		"text here": {false, true}, "text everywhere": {true, true},
	} {
		t.Run(name, func(t *testing.T) {
			found := api.FileSearch{Hits: []api.FileSearchHit{hitOf("docs/guide.md")}}
			if tt.content {
				found.Hits = []api.FileSearchHit{lineOf("docs/guide.md", 3, "  the needle here")}
			}
			e := &engine{found: one(found)}
			f := background(t, 100, 30, e)
			f.click("Find")
			if tt.machine {
				f.click("Whole machine")
			}
			if tt.content {
				f.click("Text in files")
			}
			f.type_("needle")
			if tt.machine && tt.content {
				if got := e.started(); len(got) > 0 {
					t.Fatalf("started before enter: %+v", got)
				}
				f.see("This can take long. Enter starts it.")
				f.press(enter)
			}
			all := e.started()
			if len(all) == 0 {
				t.Fatalf("nothing started\n%s\n%+v %v", strings.Join(f.screen(), "\n"), f.area.at.finder, f.client.Can(proto.CapFilesSearch))
			}
			req := all[len(all)-1]
			root := "/work/demo"
			if tt.machine {
				root = ""
			}
			if req.Machine != tt.machine || req.Content != tt.content || req.Root != root || req.Query != "needle" {
				t.Errorf("asked %+v", req)
			}
			f.see("guide.md", "/work/demo/docs", "Done", "1 found")
			f.gone("Enter starts it")
			if tt.content {
				f.see("3  the needle here")
			}
		})
	}
}

func TestFindHintsAndLimits(t *testing.T) {
	e := &engine{found: one(api.FileSearch{Hits: []api.FileSearchHit{hitOf("a.pdf")}, End: api.SearchMatches, Limit: 1000,
		Network: []string{"/mnt/nas"}, Skipped: []string{"node_modules"}})}
	f := background(t, 100, 30, e)
	f.click("Find")
	f.see("* stands for any characters", "Start in /work/demo")
	f.type_("abc")
	f.see("* stands for any characters")
	f.type_("*.pdf")
	f.gone("stands for")
	f.see("Stopped at 1,000 results. Type more to find less.", "Network drives left out: /mnt/nas",
		"Folders left out: node_modules")
	f.snapshot("find_background")
	if got := e.started(); got[len(got)-1].Query != "abc*.pdf" || got[len(got)-1].Regexp {
		t.Errorf("asked %+v", got[len(got)-1])
	}
	f.click("Regex")
	if got := e.started(); !got[len(got)-1].Regexp {
		t.Errorf("no regular expression: %+v", got[len(got)-1])
	}
}

func TestFindSaysAnExpressionIsInvalid(t *testing.T) {
	e := &engine{refuse: api.CodeExpression}
	f := background(t, 100, 30, e)
	f.click("Find")
	f.click("Regex")
	f.type_("a(")
	f.see("This is not a valid regular expression")
}

func TestFindStartIn(t *testing.T) {
	e := &engine{found: one(api.FileSearch{Failed: true, Reason: noSuchFolder})}
	f := background(t, 100, 30, e)
	f.click("Find")
	f.type_("x")
	f.click("Start in")
	f.press(tea.Key{Code: 'a', Mod: tea.ModCtrl})
	f.type_("/gone")
	n := len(e.started())
	f.press(enter)
	if got := e.started(); len(got) != n+1 || got[n].Root != "/gone" {
		t.Fatalf("asked %+v", got)
	}
	f.see("/gone is no folder")
	f.press(tea.Key{Code: 'a', Mod: tea.ModCtrl})
	f.type_("docs")
	f.press(enter)
	f.see("docs is no folder")
	if len(e.started()) != n+1 {
		t.Error("a folder that is none was searched")
	}
}

func TestFindShowsHitsWhileItRuns(t *testing.T) {
	first := []api.FileSearchHit{hitOf("one.txt"), hitOf("two.txt")}
	var more []api.FileSearchHit
	for i := range 40 {
		more = append(more, hitOf("more"+strconv.Itoa(100+i)))
	}
	release := make(chan struct{})
	e := &engine{live: func(since int) api.FileSearch {
		all := append(slices.Clone(first), more...)
		select {
		case <-release:
			return api.FileSearch{Hits: all[since:], Total: len(all), Next: len(all), Done: true}
		default:
			return api.FileSearch{Hits: first[min(since, len(first)):], Total: len(first), Next: len(first)}
		}
	}}
	f := background(t, 100, 20, e)
	f.tapOn("Find")
	f.types("t")
	f.shown("two.txt")
	f.see("Searching…")
	f.quick(tea.Key{Code: tea.KeyDown}, tea.Key{Code: tea.KeyDown})
	was := f.area.at.finder.cursor
	close(release)
	f.shown("42 found")
	if f.area.at.finder.cursor != was || f.area.at.finder.first() != 0 {
		t.Errorf("the mark moved from %q to %q", was, f.area.at.finder.cursor)
	}
}

func TestFindEndsOnEveryWayOut(t *testing.T) {
	for name, leave := range map[string]func(f *fixture){
		"new input":    func(f *fixture) { f.types("y") },
		"escape":       func(f *fixture) { f.quick(esc) },
		"back":         func(f *fixture) { f.tapOn("‹ Files") },
		"stop":         func(f *fixture) { f.tapOn("Stop") },
		"another view": func(f *fixture) { f.tapOn("❯ 1") },
		"switch":       func(f *fixture) { f.tapOn("Whole machine") },
		"close tab":    func(f *fixture) { f.tapOn("×") },
	} {
		t.Run(name, func(t *testing.T) {
			e := &engine{found: running(hitOf("one.txt"))}
			f := background(t, 100, 30, e)
			f.tapOn("Find")
			f.types("x")
			f.shown("one.txt")
			leave(f)
			f.until("the end of the search", func() bool { return e.ended("1") })
		})
	}
}

// A search that was away runs again, and one whose answers come late changes nothing.
func TestFindRunsAgainAndIgnoresTheOneBefore(t *testing.T) {
	e := &engine{found: func(n int) []api.FileSearch {
		return []api.FileSearch{{Hits: []api.FileSearchHit{hitOf("hit" + strconv.Itoa(n))}, Total: 1, Next: 1}}
	}}
	f := background(t, 100, 30, e)
	f.tapOn("Find")
	f.model.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	f.types("b")
	f.until("the end of the first", func() bool { return e.ended("1") })
	f.shown("hit2")
	f.gone("hit1")
	f.tapOn("❯ 1")
	f.until("the end of the second", func() bool { return e.ended("2") })
	f.tapOn("Files   +")
	f.shown("hit3")
}

func TestFindOpensAndShowsInItsFolder(t *testing.T) {
	e := &engine{found: one(api.FileSearch{Hits: []api.FileSearchHit{lineOf("docs/guide.md", 1, "# needle")}})}
	f := background(t, 100, 30, e)
	f.more("Find text")
	f.type_("needle")
	f.open("guide.md")
	if len(f.opened) != 1 {
		t.Fatalf("%d opened\n%s", len(f.opened), strings.Join(f.screen(), "\n"))
	}

	f = background(t, 100, 30, e)
	f.more("Find text")
	f.type_("needle")
	f.rightClick("guide.md")
	f.see("Open", "Show in its folder", "Copy path")
	f.click("Show in its folder")
	f.see("guide.md")
	f.gone("Text in files")
	if e, ok := f.area.at.browser.Selected(); !ok || e.Name != "guide.md" {
		t.Errorf("marked %q", e.Name)
	}
}

func TestFindInTheNarrowView(t *testing.T) {
	e := &engine{found: one(api.FileSearch{Hits: []api.FileSearchHit{hitOf("docs/guide.md")}})}
	d := demo()
	d.background = true
	f := roaming(t, "", d, api.Dirs{Path: d.root})
	e.serve(f.server)
	f.send(tea.WindowSizeMsg{Width: 44, Height: 30})
	f.settle()
	f.click("Find")
	f.type_("g")
	f.see("In this folder", "Whole machine", "Text in files", "guide.md")
	f.rule()
}

// Closing the Files window ends the search too.
func TestFindEndsWithTheFilesWindow(t *testing.T) {
	e := &engine{found: running(hitOf("one.txt"))}
	d := demo()
	d.background = true
	f := roaming(t, "", d, api.Dirs{Path: d.root})
	e.serve(f.server)
	f.tapOn("Find")
	f.types("x")
	f.shown("one.txt")
	f.tapOn("▱") // the button that opens and closes the window
	f.until("the end of the search", func() bool { return e.ended("1") })
}

func TestFindInTwoPanes(t *testing.T) {
	e := &engine{found: running(hitOf("one.txt"))}
	d := demo()
	d.background = true
	f := startOn(t, "", 130, 24, d)
	f.server.SetDirs(api.Dirs{Path: d.root})
	e.serve(f.server)
	f.window()
	left := f.area
	f.click("Two panes")
	right := f.area
	f.quick(ctrl('f'))
	f.types("a")
	f.shown("one.txt")
	f.quick(f6, ctrl('f'))
	f.types("b")
	f.until("both searches", func() bool { return len(e.started()) == 2 })
	got := e.started()
	if got[0].Search == got[1].Search {
		t.Errorf("both are %q", got[0].Search)
	}
	if left.at.finder.run.over || right.at.finder.run.over || e.ended("1") || e.ended("2") {
		t.Error("a search ended the other one")
	}
}

// A server without files.search searches as before.
func TestFindWithAnOlderServer(t *testing.T) {
	d := demo()
	f := opened(t, 100, 30, d)
	f.click("Find")
	f.type_("g")
	f.gone("Whole machine", "Regex")
	if f.area.at.finder != nil {
		t.Error("a search in the background")
	}
	f.press(esc, esc)
	f.more("Find text")
	f.gone("Whole machine", "Regex")
}

// dragging presses at from, moves to to and does not let go yet.
func (f *fixture) dragging(x, y, toX, toY int) {
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: toX, Y: toY})
}

func TestFindSelectsAndCopiesTheHits(t *testing.T) {
	hits := []api.FileSearchHit{lineOf("a.txt", 1, "the needle one"), lineOf("b.txt", 2, "\tmy needle two")}
	e := &engine{found: one(api.FileSearch{Hits: hits})}
	f := background(t, 100, 30, e)
	f.more("Find text")
	f.type_("needle")
	x, y := f.at("the needle one")
	f.pull(x+4, y, x+9, y)
	f.copied_("needle")

	tx, ty := f.at("my needle two")
	f.pull(x, y, tx+1, ty)
	f.copied_("the needle one\nb.txt  /work/demo\nmy")

	f.tap(x+4, y)
	if len(f.clips) != 0 || len(f.opened) != 0 {
		t.Errorf("a click copied %q and opened %d", f.clips, len(f.opened))
	}

	f.side.Mouse = func() config.Mouse {
		m := config.DefaultMouse()
		m.CopyOnSelect = false
		return m
	}
	f.pull(x, y, x+2, y)
	f.press(ctrl('c'))
	f.copied_("the")
	if f.area.SelectedText() != "the" {
		t.Errorf("the selection is %q after ctrl+c", f.area.SelectedText())
	}
	f.press(esc)
	if f.area.SelectedText() != "" {
		t.Error("esc kept the selection")
	}
}

// Hits that come in above the selected ones do not move the selection off them.
func TestFindKeepsTheSelectionWhileHitsCome(t *testing.T) {
	release := make(chan struct{})
	first := []api.FileSearchHit{lineOf("a.txt", 1, "needle a"), lineOf("b.txt", 1, "needle b")}
	more := lineOf("a.txt", 9, "needle late")
	e := &engine{live: func(since int) api.FileSearch {
		select {
		case <-release:
			if since < 3 {
				return api.FileSearch{Hits: []api.FileSearchHit{more}, Total: 3, Next: 3, Done: true}
			}
		default:
		}
		return api.FileSearch{Hits: first[min(since, len(first)):], Total: len(first), Next: len(first)}
	}}
	f := background(t, 100, 30, e)
	f.tapOn("Find")
	f.quick(tea.Key{Code: 'f', Mod: tea.ModCtrl})
	f.tapOn("Text in files")
	f.types("needle")
	f.shown("needle b")
	x, y := f.at("needle b")
	f.dragging(x, y, x+6, y)
	close(release)
	f.shown("needle late")
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x + 6, Y: y + 1})
	f.copied_("needle ")
}

// Choosing another machine ends the search on the one before, also on its server.
func TestFindEndsWithAnotherMachine(t *testing.T) {
	f := amongSearching(t, "one")
	e := &engine{found: running(hitOf("one.txt"))}
	e.serve(f.servers[""])
	f.click("▱")
	f.tapOn("Find")
	f.types("x")
	f.shown("one.txt")
	f.tapOn("demo one")
	f.until("the end of the search", func() bool { return e.ended("1") })
}

// A drag beyond the last row scrolls on and takes what comes up.
func TestFindSelectionScrollsOn(t *testing.T) {
	var hits []api.FileSearchHit
	for i := range 60 {
		hits = append(hits, hitOf("f"+strconv.Itoa(100+i)))
	}
	e := &engine{found: one(api.FileSearch{Hits: hits})}
	f := background(t, 100, 20, e)
	f.click("Find")
	f.type_("f")
	x, y := f.at("f100")
	f.pull(x, y, x+3, 19)
	if f.area.at.finder.first() == 0 {
		t.Error("the hits did not scroll")
	}
	if len(f.clips) != 1 || strings.Count(f.clips[0], "\n") < 15 {
		t.Errorf("copied %q", f.clips)
	}
}
