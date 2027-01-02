package overview

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// measured imitates overview.large.
type measured struct {
	mu     sync.Mutex
	answer api.OverviewLarge
	all    []api.OverviewLargeEntry // what All adds
}

func (m *measured) read(raw json.RawMessage) (any, string) {
	var p api.OverviewLargeRead
	_ = json.Unmarshal(raw, &p)
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.answer
	if p.All != "" {
		out.Entries = append(slices.Clone(out.Entries), m.all...)
		out.Entries = slices.DeleteFunc(out.Entries, func(e api.OverviewLargeEntry) bool {
			return (e.Function != "") != (p.All == api.LargeAllFunctions)
		})
	}
	return out, ""
}

func (m *measured) set(answer api.OverviewLarge) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.answer = answer
}

func bigFile(path string, lines, chars, changes int) api.OverviewLargeEntry {
	e := api.OverviewLargeEntry{Path: path, Lines: lines, Chars: chars, Tokens: chars / 4, Changes: changes,
		MaxLines: 500, MaxChars: 20000, Text: fmt.Sprintf("- %s: %d lines, %d characters (limit 500)", path, lines, chars)}
	if lines > e.MaxLines || chars > e.MaxChars {
		e.Over = []api.OverviewLargeExcess{{Rule: "lines_code", Value: lines, Limit: 500}}
	}
	return e
}

func bigFunction(path, name string, lines, complexity int) api.OverviewLargeEntry {
	return api.OverviewLargeEntry{Path: path, Function: name, Line: 42, Lines: lines, Complexity: complexity,
		MaxLines: 60, MaxComplexity: 15, Text: fmt.Sprintf("- %s: %s: %d lines, complexity %d (limit 60)", path, name, lines, complexity),
		Over: []api.OverviewLargeExcess{{Rule: "func_lines", Value: lines, Limit: 60}}}
}

func answerOf(revision string, entries ...api.OverviewLargeEntry) api.OverviewLarge {
	out := api.OverviewLarge{Revision: revision, AllFiles: 40, AllFunctions: 200, Entries: entries}
	for _, e := range entries {
		if e.Function == "" {
			out.Files++
		} else {
			out.Functions++
		}
	}
	return out
}

func overLimits() *measured {
	return &measured{answer: answerOf("1",
		bigFile("internal/server/api.go", 1240, 48213, 31),
		bigFile("docs/architecture.md", 286, 38910, 2),
		bigFile("internal/ui/model_with_a_very_long_file_name.go", 912, 30100, 12),
		bigFunction("internal/server/api.go", "(*Server).serve", 180, 31),
		bigFunction("cmd/main.go", "run", 90, 12)),
		all: []api.OverviewLargeEntry{bigFile("go.mod", 12, 300, 1), {Path: "a.go", Function: "f", Lines: 3, Text: "- a.go: f: 3 lines"}}}
}

// recorder keeps what the page asks of the frame.
type recorder struct {
	ui.Host
	copied, path, lacks string
	limits              string
	asked               ui.Question
	opened              []string
}

func (r *recorder) LargeLimits(_ state.ID, repo string) {
	r.limits = "repo " + repo
}
func (r *recorder) Ask(q ui.Question)    { r.asked = q }
func (r *recorder) Copy(text string)     { r.copied = text }
func (r *recorder) CopyPath(path string) { r.path = path }
func (r *recorder) Outdated(lacks string) {
	r.lacks = lacks
}
func (r *recorder) OpenFile(at api.FilesAt, spot ui.FileSpot) {
	r.opened = append(r.opened, fmt.Sprintf("%s %s:%d", at.Root, at.Path, spot.Line))
}

// showLarge shows the page of the single repository of a folder.
func showLarge(t testing.TB, width, height int, m *measured, lacks ...string) (*fixture, *recorder) {
	t.Helper()
	d := &fake{repos: []string{""}, byName: map[string]api.OverviewRepo{"": simple("main")}}
	d.large = m.read
	f := start(t, width, height, d, lacks...)
	f.open()
	r := &recorder{Host: f.area.host}
	f.area.host = r
	f.area.ShowLarge("")
	f.sync()
	return f, r
}

func TestLargeScreens(t *testing.T) {
	for _, width := range []int{40, 100, 160} {
		f, _ := showLarge(t, width, 20, overLimits())
		f.has("api.go")
		f.snapshot(fmt.Sprintf("largefiles%d", width))
	}
}

func TestLargeWithNothingOneAndMany(t *testing.T) {
	m := &measured{answer: answerOf("1")}
	f, r := showLarge(t, 100, 20, m)
	f.has("Nothing is over its limit.", "files 0")
	f.key("y")
	if r.copied != "" {
		t.Errorf("copied %q", r.copied)
	}

	m.set(answerOf("2", bigFile("one.go", 600, 100, 0)))
	f.key("r")
	f.has("one.go", "1 files", "600 lines")

	var many []api.OverviewLargeEntry
	for i := range 50 {
		many = append(many, bigFile(fmt.Sprintf("f%02d.go", i), 600+i, 30000, 0))
	}
	answer := answerOf("3", many...)
	answer.Truncated = true
	m.set(answer)
	f.key("r")
	f.has("50 files", "not all are listed", "f00.go")
	f.key("end")
	f.has("f49.go")
	f.hasNot("f00.go")
}

func TestLargeSelectsAndCopies(t *testing.T) {
	f, r := showLarge(t, 100, 20, overLimits())
	f.key("y")
	want := "Files over the limit in demo:\n" +
		"- internal/server/api.go: 1240 lines, 48213 characters (limit 500)\n" +
		"- docs/architecture.md: 286 lines, 38910 characters (limit 500)\n" +
		"- internal/ui/model_with_a_very_long_file_name.go: 912 lines, 30100 characters (limit 500)\n"
	if r.copied != want {
		t.Errorf("all:\n%q", r.copied)
	}
	f.key("down")
	f.key("space")
	f.has("1 selected", "286 lines")
	f.click("Copy list")
	if want := "Files over the limit in demo:\n- docs/architecture.md: 286 lines, 38910 characters (limit 500)\n"; r.copied != want {
		t.Errorf("checked:\n%q", r.copied)
	}
	f.key("ctrl+a")
	f.has("3 selected")
	f.key("ctrl+a")
	f.has("3 files")

	f.area.largeDo(largeMsg{do: "line", e: bigFile("a\x1b[31m\n\u202eb.go", 1, 1, 0)})
	if strings.ContainsAny(r.copied, "\x1b\n\u202e") {
		t.Errorf("control characters in %q", r.copied)
	}
	f.area.largeDo(largeMsg{do: "path", e: bigFile("go.mod", 1, 1, 0)})
	if r.path != "go.mod" {
		t.Errorf("path %q", r.path)
	}
}

func TestLargeViewsSortingAndOpening(t *testing.T) {
	f, r := showLarge(t, 160, 20, overLimits())
	order := func(want ...string) {
		t.Helper()
		var got []string
		for _, e := range f.area.at.large.shown() {
			got = append(got, e.Path[strings.LastIndexByte(e.Path, '/')+1:]+e.Function)
		}
		if !slices.Equal(got, want) {
			t.Errorf("order %q, want %q", got, want)
		}
	}
	long := "model_with_a_very_long_file_name.go"
	order("api.go", "architecture.md", long)
	f.click("Lines")
	order("api.go", long, "architecture.md")
	f.area.press(spotLargeSort + "0")
	order("architecture.md", "api.go", long)
	f.click("30 days")
	order("api.go", long, "architecture.md")

	f.click("functions 2")
	f.sync()
	order("api.go(*Server).serve", "main.gorun") // by lines, functions have no changes
	f.click("Branches")
	f.click("Lines")
	order("api.go(*Server).serve", "main.gorun")
	f.click("Copy list")
	if !strings.HasPrefix(r.copied, "Functions over the limit in demo:\n") {
		t.Errorf("copied %q", r.copied)
	}
	f.click("(*Server).serve")
	f.key("enter")
	if want := "/work/demo internal/server/api.go:42"; !slices.Equal(r.opened, []string{want, want}) {
		t.Errorf("opened %q", r.opened)
	}
	f.click("all 200")
	f.sync()
	order("api.go(*Server).serve", "main.gorun", "a.gof")
	f.click("files 3")
	f.sync()
	f.click("all 40")
	f.sync()
	f.has("go.mod")

	f.click("‹ demo")
	f.sync()
	if f.area.at.large != nil {
		t.Error("still on the page of large files")
	}
}

func TestLargeSwitchedOff(t *testing.T) {
	f, _ := showLarge(t, 100, 20, &measured{answer: api.OverviewLarge{Off: true, Revision: "off"}})
	f.has("Switched off for this project.")
}

func TestLargeFromAnOlderServer(t *testing.T) {
	f, r := showLarge(t, 100, 20, overLimits(), proto.CapLargeFiles)
	f.has("Large files need a newer version of qcrew.", "Update")
	f.click("Update")
	if r.lacks == "" {
		t.Error("no update offered")
	}
	for _, q := range f.server.Requests() {
		if q.Method == api.MethodOverviewLarge {
			t.Error("an older server is asked")
		}
	}
}

// TestLargeNews reads again when the server says so, and keeps what is checked and where the view is.
func TestLargeNews(t *testing.T) {
	var many []api.OverviewLargeEntry
	for i := range 30 {
		many = append(many, bigFile(fmt.Sprintf("f%02d.go", i), 900-i, 30000, 0))
	}
	m := &measured{answer: answerOf("1", many...)}
	f, _ := showLarge(t, 100, 20, m)
	f.click("Lines")
	for range 20 {
		f.key("down")
	}
	f.key("space")
	v := f.area.at.large
	top := v.top
	sp, _ := f.client.Tab()

	m.set(answerOf("2", append(many, bigFile("new.go", 100000, 1, 0))...))
	f.server.Large(sp.ID, api.OverviewLargeNews{Revision: "2", Files: 31})
	f.wait("the new list", func() bool { return v.data.Revision == "2" })
	f.sync()
	if v.top != top || !v.checked[largeID(many[20])] || v.curID != largeID(many[20]) {
		t.Errorf("top %d was %d, checked %v, on %q", v.top, top, v.checked, v.curID)
	}
	if news, ok := f.client.Large(sp.ID, ""); !ok || news.Files != 31 {
		t.Errorf("the client knows %+v", news)
	}
}

func TestLargeFromTheActions(t *testing.T) {
	d := &fake{repos: []string{""}, byName: map[string]api.OverviewRepo{"": simple("main")}}
	f := start(t, 100, 30, d)
	f.server.Answer(api.MethodOverviewLarge, overLimits().read)
	f.open()
	f.send(tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl})
	for _, r := range "large files" {
		f.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	f.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	f.wait("the list", func() bool { return f.shows("architecture.md") })
}

func TestLargeLimitsAndAllowing(t *testing.T) {
	f, r := showLarge(t, 100, 20, overLimits())
	var sent api.OverviewLimitsChange
	var mu sync.Mutex
	f.server.Answer(api.MethodOverviewSetLimits, func(raw json.RawMessage) (any, string) {
		mu.Lock()
		defer mu.Unlock()
		_ = json.Unmarshal(raw, &sent)
		return api.OverviewLimits{}, ""
	})
	f.click("Limits")
	if r.limits != "repo " {
		t.Errorf("limits %q", r.limits)
	}
	list := f.area.at.large.shown()
	choices := f.area.largeChoices(0)
	i := slices.IndexFunc(choices, func(c ui.Choice) bool { return c.Label == "Allow this size…" })
	if i < 0 {
		t.Fatalf("no such entry in %+v", choices)
	}
	f.area.largeDo(choices[i].Msg.(largeMsg))
	if r.asked.Title != "Allow this size?" || r.asked.Named == nil {
		t.Fatalf("asked %+v", r.asked)
	}
	f.area.largeDo(r.asked.Named("one document").(largeMsg))
	f.wait("the change", func() bool { mu.Lock(); defer mu.Unlock(); return sent.Change != "" })
	mu.Lock()
	defer mu.Unlock()
	if sent.Change != api.LimitsAllow || sent.Path != list[0].Path || sent.Reason != "one document" {
		t.Errorf("sent %+v", sent)
	}
}

func TestLargeAllowingOnAnOlderServer(t *testing.T) {
	f, r := showLarge(t, 100, 20, overLimits(), proto.CapLargeLimits)
	f.area.largeDo(largeMsg{do: "ask", e: bigFile("a.go", 600, 1, 0)})
	if r.lacks != "Allowing a size" {
		t.Errorf("lacks %q", r.lacks)
	}
}
