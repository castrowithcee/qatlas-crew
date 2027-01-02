package files

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look/looktest"
)

const deadline = 30 * time.Second

// disk is what the imitated server has on its machine. Its fields are guarded
// by the server, which only one goroutine of a test changes between answers.
type disk struct {
	change  chan func() // applied before the next answer
	root    string
	folders map[string][]api.FileEntry // by root and path
	files   map[string]api.FileContent
	marks   map[string]string
	matches api.FileMatches
	part    int // entries per answer, 0 for all
	// large is what overview.large says of the repository the folder is, nil for a folder that is none.
	large *api.OverviewLarge
	// background makes it a server with files.search, which the older tests of Find are without.
	background bool
	writable
	inParts
}

func newDisk() *disk {
	return &disk{
		change: make(chan func(), 16), root: "/work/demo",
		folders: map[string][]api.FileEntry{}, files: map[string]api.FileContent{},
	}
}

func dir(name string) api.FileEntry { return api.FileEntry{Name: name, Kind: api.FileKindDir} }

func file(name string) api.FileEntry {
	return api.FileEntry{Name: name, Kind: api.FileKindFile, Size: 12}
}

func text(s string) api.FileContent {
	return api.FileContent{Status: api.FileText, Text: s, Size: int64(len(s))}
}

func (d *disk) rootOf(at api.FilesAt) string {
	if at.Root != "" {
		return at.Root
	}
	return d.root
}

func key(root, path string) string { return root + "|" + path }

// set changes what is on the disk, safe while the server answers.
func (d *disk) set(fn func()) { d.change <- fn }

func (d *disk) apply() {
	for {
		select {
		case fn := <-d.change:
			fn()
		default:
			return
		}
	}
}

func decode[T any](raw json.RawMessage) (v T) {
	_ = json.Unmarshal(raw, &v)
	return v
}

func (d *disk) list(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesList](raw)
	root := d.rootOf(p.FilesAt)
	entries, ok := d.folders[key(root, p.Path)]
	if !ok {
		return nil, api.CodeNotFound
	}
	out := api.FileList{Root: root, Revision: fmt.Sprint(len(entries), entries[:min(len(entries), 20)])}
	if out.Revision == p.Revision {
		out.Unchanged = true
		return out, ""
	}
	out.Total, out.Entries = len(entries), entries[p.Offset:]
	if d.part > 0 && len(out.Entries) > d.part {
		out.Entries, out.Next = out.Entries[:d.part], p.Offset+d.part
	}
	return out, ""
}

func (d *disk) read(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesRead](raw)
	root := d.rootOf(p.FilesAt)
	c, ok := d.files[key(root, p.Path)]
	if !ok {
		return nil, api.CodeNotFound
	}
	c.Root, c.Revision = root, revisionOf(c)
	if large(len(c.Text)) {
		c.Status, c.Text, c.Revision = api.FileTooLarge, "", "too large "+c.Revision
	}
	if c.Revision == p.Revision {
		return api.FileContent{Root: root, Revision: c.Revision, Unchanged: true}, ""
	}
	return c, ""
}

func (d *disk) gitMarks(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesMarks](raw)
	marks := map[string]string{}
	for path, mark := range d.marks {
		if parentKey(path) == p.Path {
			marks[path[strings.LastIndexByte(path, '/')+1:]] = mark
		}
	}
	out := api.FileMarks{Root: d.rootOf(p.FilesAt), Revision: fmt.Sprint(marks), Marks: marks}
	if out.Revision == p.Revision {
		return api.FileMarks{Root: out.Root, Revision: out.Revision, Unchanged: true}, ""
	}
	return out, ""
}

func (d *disk) search(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesSearch](raw)
	if p.Query == "" {
		return api.FileMatches{}, ""
	}
	out := d.matches
	out.Root = d.rootOf(p.FilesAt)
	return out, ""
}

// fixture is the user interface with the area of the files.
type fixture struct {
	parts  colorParts // stands in for the highlighter of the files opened, if set
	t      *testing.T
	server *clienttest.Server
	client *client.Client
	model  *ui.Model
	area   *Area
	opened []*File
	disk   *disk
	pauses []draftMsg
	ends   []tea.Msg // of the hints with Undo, sent by the tests that let them end
	quit   bool
	copied bool
	clip   string   // what was copied last
	second bool     // the next click counts as the second one of a double click
	clips  []string // what was copied, in turn
	side   *ui.Sidebar
}

// paced decides which clicks are a double click, which else the time does.
type paced struct {
	*Area
	f *fixture
}

func (p paced) Update(msg tea.Msg) (tea.Cmd, bool) { return p.Area.Update(p.f.paced(msg)) }

type pacedFile struct {
	*File
	f *fixture
}

func (p pacedFile) Update(msg tea.Msg) (tea.Cmd, bool) { return p.File.Update(p.f.paced(msg)) }

func (f *fixture) paced(msg tea.Msg) tea.Msg {
	if g, ok := msg.(ui.Gesture); ok && (g.Kind == ui.Click || g.Kind == ui.DoubleClick) && g.Button == ui.Left {
		if g.Kind = ui.Click; f.second {
			g.Kind = ui.DoubleClick
		}
		msg = g
	}
	return msg
}

func start(t *testing.T, width, height int, d *disk, lacks ...string) *fixture {
	t.Helper()
	return startOn(t, "", width, height, d, lacks...)
}

// startOn is start with a server that names its operating system.
func startOn(t *testing.T, os string, width, height int, d *disk, lacks ...string) *fixture {
	t.Helper()
	return startWith(t, &ui.Sidebar{}, os, width, height, d, lacks...)
}

// startWith is startOn with what the client remembers from the last time.
func startWith(t *testing.T, side *ui.Sidebar, os string, width, height int, d *disk, lacks ...string) *fixture {
	t.Helper()
	if !d.background {
		lacks = append(lacks, proto.CapFilesSearch)
	}
	server, conn := clienttest.StartOn(t, os, func(s *state.Session) { s.NewSpace("demo", "") }, lacks...)
	d.serve(server)
	quiet := config.Default().Notify
	quiet.Copied = false // a test would wait for the end of its hint
	side.Alerts = &ui.Alerts{Settings: func() config.Notify { return quiet }}
	room := ui.PaneRoom(width, height, side)
	c, err := client.Attach(conn, room, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	f := &fixture{t: t, server: server, client: c, disk: d, side: side}
	f.area = f.newArea()
	side.UndoAfter = f.after
	made := false
	f.model = ui.NewModel(c, room, side, func(c *client.Client, tab *state.Tab) ui.Area {
		if tab.Kind == state.KindFile {
			return f.newFile(c, tab)
		}
		if made { // the one of a further tab takes its place
			f.area = f.newArea()
		}
		made = true
		return paced{f.area, f}
	})
	f.send(tea.WindowSizeMsg{Width: width, Height: height})
	f.settle()
	server.Requests()
	return f
}

func (f *fixture) newArea() *Area {
	area := New(f.client)
	area.Markdown = f.side
	area.after = f.after
	return area
}

// after has tests send the refreshes and the pauses themselves.
func (f *fixture) after(_ time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
	switch msg := fn(time.Time{}).(type) {
	case draftMsg:
		f.pauses = append(f.pauses, msg)
	default:
		if fmt.Sprintf("%T", msg) == "ui.undoGone" {
			f.ends = append(f.ends, msg)
		}
	}
	return nil
}

func (f *fixture) newFile(c *client.Client, tab *state.Tab) ui.Area {
	file := NewFile(c, tab.Dir, tab.Path)
	file.after = f.after
	file.Markdown = f.side
	if f.parts != nil {
		file.parts = f.parts
	}
	f.opened = append(f.opened, file)
	return pacedFile{file, f}
}

// file is what the active tab or the Files window over it shows, nil if that is no file.
func (f *fixture) file() *File {
	_, tab := f.client.Tab()
	for _, one := range f.opened {
		if one.shown && one.space == "" || one.shown && tab.Kind == state.KindFile && one.root == tab.Dir && one.path == tab.Path {
			return one
		}
	}
	return nil
}

// editor is what is edited in the active tab, nil if nothing is.
func (f *fixture) editor() *buffer {
	if file := f.file(); file != nil && file.Editing() {
		return file.buf
	}
	return nil
}

// front is what the active tab shows, the list if it is no file.
func (f *fixture) front() *base {
	if file := f.file(); file != nil {
		return &file.base
	}
	return &f.area.base
}

// listed shows the list in a tab, as earlier versions and commands do. There it has the whole width.
func (f *fixture) listed() {
	f.t.Helper()
	sp, _ := f.client.Tab()
	f.client.OpenTab(api.TabOpen{Kind: state.KindFiles, Space: sp.ID}, func(_ api.TabOpened, err error) {
		if err != nil {
			f.t.Error(err)
		}
	})
	f.settle()
}

// leave shows the terminal in place of the files.
func (f *fixture) leave() {
	f.t.Helper()
	f.click("❯ 1")
}

// send passes messages to the model and runs what the area asks to be run.
func (f *fixture) send(msgs ...tea.Msg) {
	for _, m := range msgs {
		_, cmd := f.model.Update(m)
		f.run(cmd)
	}
}

func (f *fixture) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch m := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range m {
			f.run(c)
		}
	case tea.QuitMsg:
		f.quit = true
	case nil:
	default:
		if fmt.Sprintf("%T", m) == "tea.setClipboardMsg" {
			f.copied, f.clip = true, fmt.Sprint(m)
			f.clips = append(f.clips, f.clip)
		}
		f.send(m)
	}
}

// settle takes in everything until no request of the area is open.
func (f *fixture) settle() {
	f.t.Helper()
	for range 6 { // each answer may cause a further request, most when editing from the list
		answered := false
		f.client.Call(api.MethodStateGet, nil, func(json.RawMessage, error) { answered = true })
		testutil.WaitFor(f.t, deadline, "the answers", func() bool {
			f.wake()
			busy := len(f.area.busy)
			for _, file := range f.opened {
				busy += len(file.busy) + len(file.moves)
			}
			return answered && busy == 0
		})
	}
}

// wake lets the model take in what came, as its program does.
func (f *fixture) wake() { f.send(ui.Wake()) }

// screen is what the terminal shows, without styles.
func (f *fixture) screen() []string {
	out := strings.Split(ansi.Strip(f.model.View().Content), "\n")
	for _, problem := range looktest.Untipped(f.front().targets, f.front().TipAt) {
		f.t.Error(problem) // every button on the screen explains itself
	}
	return out
}

// rule measures the tooltips of the buttons on the screen.
func (f *fixture) rule() {
	f.t.Helper()
	looktest.WantRule(f.t, f.model, map[looktest.Case]int{})
}

func (f *fixture) shows(want string) bool {
	return slices.ContainsFunc(f.screen(), func(l string) bool { return strings.Contains(l, want) })
}

func (f *fixture) see(want ...string) {
	f.t.Helper()
	for _, w := range want {
		if !f.shows(w) {
			f.t.Fatalf("no %q on the screen\n%s", w, strings.Join(f.screen(), "\n"))
		}
	}
}

func (f *fixture) gone(want ...string) {
	f.t.Helper()
	for _, w := range want {
		if f.shows(w) {
			f.t.Fatalf("%q is on the screen\n%s", w, strings.Join(f.screen(), "\n"))
		}
	}
}

// tap is a short click. The press starts nothing but the timer of a long one,
// which is left out: it really waits.
func (f *fixture) tap(x, y int) {
	f.t.Helper()
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
}

// click clicks on the first text of the screen that reads as label, "Files" being the view and not the window.
func (f *fixture) click(label string) {
	f.t.Helper()
	for y, line := range f.screen() {
		if at := strings.Index(line, label); at >= 0 && (y > 0 || !strings.Contains("▱ Files", label)) {
			x := utf8.RuneCountInString(line[:at])
			f.tap(x, y)
			f.settle()
			return
		}
	}
	if icon := map[string]string{"Git": "⎇", "Files": "▱", "Hidden": "◉"}[label]; icon != "" { // a row without room for the names
		f.click(icon)
		return
	}
	f.t.Fatalf("no %q to click\n%s", label, strings.Join(f.screen(), "\n"))
}

// more picks an entry of the menu behind "More".
func (f *fixture) more(label string) {
	f.t.Helper()
	f.click("More")
	f.click(label)
}

// open double-clicks a row of a list.
func (f *fixture) open(label string) {
	f.t.Helper()
	f.click(label)
	f.second = true
	f.click(label)
	f.second = false
}

func (f *fixture) press(keys ...tea.Key) {
	f.t.Helper()
	for _, k := range keys {
		f.send(tea.KeyPressMsg(k), tea.KeyReleaseMsg(k))
	}
	f.settle()
}

func (f *fixture) type_(s string) {
	f.t.Helper()
	for _, r := range s {
		f.press(tea.Key{Code: r, Text: string(r)})
	}
}

var (
	esc   = tea.Key{Code: tea.KeyEscape}
	enter = tea.Key{Code: tea.KeyEnter}
)

// refresh lets the time for the next refresh pass.
func (f *fixture) refresh() {
	f.t.Helper()
	f.send(tickMsg{f.front().beat})
	f.settle()
}

// requests returns the methods the server got since the last call.
func (f *fixture) requests() []string {
	f.t.Helper()
	f.settle()
	return clienttest.Methods(f.server.Requests())
}

// snapshot compares the screen with a file. QCREW_SNAP_UPDATE=1 rewrites it.
func (f *fixture) snapshot(name string) {
	f.t.Helper()
	f.compare(name, f.screen())
}

func (f *fixture) compare(name string, lines []string) {
	f.t.Helper()
	var b strings.Builder
	for _, line := range lines {
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	path := filepath.Join("testdata", name+".txt")
	if os.Getenv("QCREW_SNAP_UPDATE") == "1" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	if got := b.String(); got != strings.ReplaceAll(string(want), "\r\n", "\n") {
		f.t.Errorf("screen differs from %s\n%s", path, got)
	}
}

// snapshotArea compares what the area alone draws in the given size.
func (f *fixture) snapshotArea(name string, width, height int) {
	f.t.Helper()
	out, _ := f.front().area.View(width, height, true)
	f.compare(name, strings.Split(ansi.Strip(out), "\n"))
}
