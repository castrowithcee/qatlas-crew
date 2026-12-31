package ui

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dlclark/regexp2/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// fleet is a user interface among machines, for a bubble of synctest: time
// passes only in pass. All sessions start with the same two panes, so that every
// id exists on every machine.
type fleet struct {
	*fixture
	layout  store.Layout
	all     *machines.Manager
	mu      sync.Mutex                    // for connections that are made at the same time
	servers map[string]*clienttest.Server // the newest by target, "" for this machine
	refuse  map[string]error              // instead of a server
	block   map[string]bool               // connections that never end
	areas   []*testKeeper                 // in the order their tabs were shown
	files   bool                          // every session has a tab with files from the start
	disks   map[string]*clienttest.Files  // by target
	lacks   map[string][]string           // capabilities a server does not have
	extras  []*proto.Conn                 // the connections for copying files
	// versions are the program versions of servers by target, "" keeps that of clienttest.
	versions map[string]string
	// changes are made to the session of a new connection.
	changes map[string]func(*state.Session)
}

// The ids on every machine.
const (
	spaceID, tabID        = "sp_2", "tb_4"
	firstPane, secondPane = "pn_5", "pn_8"
)

// testKeeper is an area with unsaved work.
type testKeeper struct {
	testArea
	work   Work
	client *client.Client
	at     api.FilesAt // in the Files window
}

// ShowFolder implements FolderShower.
func (k *testKeeper) ShowFolder(at api.FilesAt) {
	if at.Root == "" {
		at.Root = "/home/me"
	}
	k.at = at
}

// Folder implements FolderShower.
func (k *testKeeper) Folder() api.FilesAt { return k.at }

// FilesDropAt implements FilesDropper.
func (k *testKeeper) FilesDropAt(int, int) FilesDrop {
	return FilesDrop{In: k.at, At: Rect{Width: 9, Height: 3}}
}

func (k *testKeeper) Unsaved() Work              { return k.work }
func (k *testKeeper) Store() tea.Cmd             { return nil }
func (k *testKeeper) Reconnect(c *client.Client) { k.client = c }

func twoPanes(name string) func(*state.Session) {
	return func(s *state.Session) {
		sp, _ := s.FindSpace(s.NewSpace(name, ""))
		_, _ = s.SplitPane(sp.Tabs[0].Pane.ID, state.Right, 0)
	}
}

func (f *fleet) serve(target string) *proto.Conn {
	name := "home"
	if target != "" {
		name = "on " + target
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	setup, files := twoPanes(name), f.files
	session := func(s *state.Session) {
		setup(s)
		if files {
			_, _ = s.NewTabOf(state.Content{Kind: state.KindFiles, Dir: "/srv"}, spaceID, "", "", "")
		}
	}
	start := clienttest.Start
	if version := f.versions[target]; version != "" {
		start = func(t testing.TB, setup func(*state.Session), lacks ...string) (*clienttest.Server, *proto.Conn) {
			return clienttest.StartVersion(t, version, setup, lacks...)
		}
	}
	s, conn := start(f.t, session, f.lacks[target]...)
	f.disk(target).Serve(s)
	if change := f.changes[target]; change != nil {
		s.Change(change)
	}
	f.servers[target] = s
	return conn
}

func (f *fleet) disk(target string) *clienttest.Files {
	if f.disks[target] == nil {
		f.disks[target] = clienttest.NewFiles("/srv", nil)
	}
	return f.disks[target]
}

func (f *fleet) serveExtra(_ context.Context, m remote.Machine, _ bool) (*proto.Conn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.refuse[m.Target]; err != nil {
		return nil, err
	}
	s, conn := clienttest.Start(f.t, nil, f.lacks[m.Target]...)
	f.disk(m.Target).Serve(s)
	f.extras = append(f.extras, conn)
	return conn, nil
}

func newFleet(t *testing.T, targets ...string) *fleet {
	t.Helper()
	return fleetWith(t, false, targets...)
}

// fleetWith is newFleet, with files as in fleet.
func fleetWith(t *testing.T, files bool, targets ...string) *fleet {
	t.Helper()
	return fleetStarted(t, files, nil, targets...)
}

// fleetStarted is fleetWith, with what before sets up ahead of the first connection.
func fleetStarted(t *testing.T, files bool, before func(*fleet, *Sidebar), targets ...string) *fleet {
	t.Helper()
	f := &fleet{files: files, fixture: &fixture{t: t, clock: &clock{}}, servers: map[string]*clienttest.Server{}, refuse: map[string]error{}, block: map[string]bool{},
		disks: map[string]*clienttest.Files{}, lacks: map[string][]string{}, versions: map[string]string{}}
	f.layout = store.Layout{Root: filepath.Join(t.TempDir(), "crew")}
	for _, target := range targets {
		if _, err := remote.Add(f.layout, target, target, ""); err != nil {
			t.Fatal(err)
		}
	}
	side := &Sidebar{Prompts: &Prompts{Dir: t.TempDir()}, Alerts: &Alerts{
		Settings: func() config.Notify {
			return config.Notify{Delivery: config.DeliveryCrew, Position: config.BottomRight, Copied: true}
		},
		Env: func(string) string { return "" }, System: &teller{},
	}}
	if before != nil {
		before(f, side)
	}
	room := PaneRoom(wide, 24, side)
	own, err := client.Attach(f.serve(""), room, "/work")
	if err != nil {
		t.Fatal(err)
	}
	f.all = machines.New(machines.Options{Layout: f.layout, Own: own, Size: room, Dir: "/work", DialExtra: f.serveExtra,
		Dial: func(ctx context.Context, m remote.Machine, _ bool) (*proto.Conn, error) {
			if f.blocked(m.Target) {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			if err := f.refuse[m.Target]; err != nil {
				return nil, err
			}
			return f.serve(m.Target), nil
		}})
	t.Cleanup(f.all.Close)
	f.model = NewMachines(f.all, room, side, func(c *client.Client, t *state.Tab) Area {
		if t.Kind != state.KindFiles {
			return nil
		}
		k := &testKeeper{testArea: testArea{title: "Files"}, client: c}
		f.areas = append(f.areas, k)
		return k
	})
	t.Cleanup(f.model.transfers.all.Close)
	f.model.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	f.model.copy = func(string) {}
	f.readKeys(ownBindings)
	f.send(tea.WindowSizeMsg{Width: wide, Height: 24})
	f.settle()
	f.quiet()
	return f
}

// opened shows the files of the machine in view and returns their area.
func (f *fleet) opened() *testKeeper {
	f.t.Helper()
	if f.fixture.has("view:files") { // it shows already
		f.on("view:files")
	} else {
		f.on("area:files")
	}
	f.settle()
	return f.areas[len(f.areas)-1]
}

func (f *fleet) blocked(target string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.block[target]
}

// settle lets everything happen that needs no time.
func (f *fleet) settle() {
	for {
		synctest.Wait()
		select {
		case <-f.model.wake():
			f.send(wakeMsg{})
		case <-f.model.transfers.all.Wake():
			f.send(transferMsg{})
		default:
			return
		}
	}
}

// pass lets time pass.
func (f *fleet) pass(d time.Duration) {
	end := time.After(d)
	for {
		select {
		case <-f.model.wake():
			f.send(wakeMsg{})
		case <-f.model.transfers.all.Wake():
			f.send(transferMsg{})
		case <-end:
			f.settle()
			return
		}
	}
}

// quiet forgets what the servers were asked for.
func (f *fleet) quiet() {
	for _, s := range f.servers {
		s.Requests()
	}
}

// got returns what a server was asked for since the last call, apart from size,
// focus and the way to the background.
func (f *fleet) got(target string) []string {
	f.t.Helper()
	f.settle()
	var out []string
	for _, r := range f.servers[target].Requests() {
		switch r.Method {
		case api.MethodClientResize, api.MethodClientFocus, api.MethodClientBackground:
		default:
			out = append(out, r.Method+" "+r.Params)
		}
	}
	return out
}

func (f *fleet) wants(target string, want ...string) {
	f.t.Helper()
	if got := f.got(target); !slices.Equal(got, want) {
		f.t.Errorf("%q got\n  %s\nwant\n  %s", target, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func (f *fleet) id(target string) string {
	f.t.Helper()
	for _, one := range f.all.Machines() {
		if one.Target == target {
			return one.ID
		}
	}
	f.t.Fatalf("no machine %q", target)
	return ""
}

func (f *fleet) goTo(target string) {
	f.t.Helper()
	f.send(does(func(m *Model) { m.showMachine(f.id(target), destination{}) }))
	f.settle()
	if got := f.model.machine.now.Target; got != target {
		f.t.Fatalf("%q shows, want %q", got, target)
	}
}

// does runs a function within an Update, as a click or a key does.
type does func(*Model)

func (d does) fire(m *Model) { d(m) }

// x is what a server gets when x is typed.
func (f *fleet) x() string { return typed(f.model.client.Focused(), "x") }

func (f *fleet) panes() []state.ID {
	f.t.Helper()
	if _, tab := f.model.client.Tab(); tab == nil {
		f.t.Fatal("no tab shows")
	}
	return groupPanes(f.model.client.Client)
}

// show lets a server send a screen of the first pane.
func (f *fleet) show(target, text string) {
	f.servers[target].Show(firstPane, clienttest.Screen(20, 3, text))
	f.settle()
}

func (f *fleet) screen() string { return ansi.Strip(f.model.View().Content) }

func (f *fleet) sees(want string, is bool) {
	f.t.Helper()
	if s := f.screen(); strings.Contains(s, want) != is {
		f.t.Errorf("%q on the screen: %t, want %t\n%s", want, !is, is, s)
	}
}

// syntaxClock keeps the clock of the syntax colors running. Matching starts its goroutine and ends it when unused, and
// one started in a bubble outlives it.
var syntaxClock = sync.OnceValue(func() error {
	re := regexp2.MustCompile("x")
	re.MatchTimeout = 24 * time.Hour
	_, err := re.MatchString("x")
	return err
})

func inBubble(t *testing.T, fn func(t *testing.T)) {
	t.Helper()
	if err := syntaxClock(); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, fn)
}

func TestSwitchShowsTheOtherMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one", "two")
		first := f.panes()
		if sp, tab := f.model.client.Tab(); sp.ID != spaceID || tab.ID != tabID || !slices.Equal(first, []state.ID{firstPane, secondPane}) {
			t.Fatalf("the ids are %s, %s and %v", sp.ID, tab.ID, first)
		}
		f.show("", "it is here")
		f.sees("it is here", true)

		f.goTo("one")
		if !slices.Equal(f.panes(), first) {
			t.Errorf("the ids differ: %v and %v", f.panes(), first)
		}
		f.sees("it is here", false) // though the pane has the same id
		f.show("one", "it is there")
		f.sees("it is there", true)
		f.sees("on one", true)
		f.quiet()
		f.send(keys("x")...)
		f.wants("one", f.x())
		f.wants("")

		f.goTo("two")
		f.sees("it is there", false)
		f.goTo("")
		f.show("", "back here")
		f.sees("back here", true)
	})
}

// The place is reached although the machine only shows its panes afterwards.
func TestSwitchToAPane(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		pane := f.panes()[1]
		f.send(does(func(m *Model) { m.showMachine(f.id("one"), destination{pane: pane}) }))
		f.send(keys("x")...) // typed at once, so it is for that pane
		f.settle()
		got := f.got("one")
		if len(got) != 2 || !strings.HasPrefix(got[0], "pane.focus") || !strings.Contains(got[1], `"pane":"`+string(pane)+`"`) {
			t.Errorf("got %q", got)
		}
		f.wants("")
	})
}

// splitOwn puts a group beside the one of the own machine and returns that one.
func splitOwn(f *fleet) state.ID {
	f.servers[""].Change(func(s *state.Session) {
		_, _ = s.SplitStack(s.Spaces[0].Stacks()[0].ID, state.Right, 0, "", "")
	})
	f.settle()
	return f.model.space().Stacks()[0].ID
}

func TestNothingBegunReachesAnotherMachine(t *testing.T) {
	press := func(x, y int) tea.Msg { return tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y} }
	move := func(x, y int) tea.Msg { return tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y} }
	letGo := func(x, y int) tea.Msg { return tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y} }
	tests := map[string]struct {
		begin func(f *fleet)
		end   []tea.Msg
	}{
		"menu": {func(f *fleet) { f.model.paneMenu(firstPane, 40, 5) }, []tea.Msg{letGo(41, 6)}},
		"question": {func(f *fleet) {
			f.model.askCloseSpace(spaceID)
			f.settle()
			if f.model.pop == nil {
				f.t.Fatal("no question")
			}
		}, nil},
		"border": {func(f *fleet) {
			x, y := f.find("line:" + string(splitOwn(f)))
			f.send(press(x, y+2), move(x+3, y+2))
		}, []tea.Msg{move(70, 5), letGo(72, 5)}},
		"selection":   {func(f *fleet) { x, y := f.find("pane:" + firstPane); f.send(press(x+1, y+1), move(x+4, y+1)) }, []tea.Msg{move(50, 5), letGo(50, 6)}},
		"tab":         {func(f *fleet) { x, y := f.find("tab:" + tabID); f.send(press(x+1, y), move(x+5, y)) }, []tea.Msg{letGo(45, 0)}},
		"space":       {func(f *fleet) { x, y := f.find("space:" + spaceID); f.send(press(x+1, y), move(x+1, y+2)) }, []tea.Msg{letGo(3, 4)}},
		"tab name":    {func(f *fleet) { f.model.startRename(tabID) }, nil},
		"pane name":   {func(f *fleet) { f.model.renamePane(firstPane) }, nil},
		"copy mode":   {func(f *fleet) { f.send(keys("ctrl+b", "[")...) }, nil},
		"resize mode": {func(f *fleet) { f.send(keys("ctrl+b", "r")...) }, nil},
		"prefix":      {func(f *fleet) { f.send(keys("ctrl+b")...) }, nil},
		"folder":      {func(f *fleet) { f.model.newSpace() }, nil},
		"goto":        {func(f *fleet) { f.model.showGoTo() }, nil},
		"prompt": {func(f *fleet) {
			f.servers[""].Describe(api.Pane{ID: firstPane, Status: api.StatusRunning, Agent: "claude"})
			f.settle()
			f.model.openPrompt(firstPane, nil)
		}, nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f := newFleet(t, "one")
				f.show("", "text to select")
				tt.begin(f)
				f.goTo("one")
				f.show("one", "text to select")
				f.quiet()
				f.send(tt.end...)
				f.wants("one")
				if f.model.pop != nil || !f.model.free() || f.model.mode.kind != noMode {
					t.Error("something is still open")
				}
				f.send(keys("x")...)
				f.wants("one", f.x())
				f.wants("")
			})
		})
	}
}

// An answer for the first machine that comes while the other one shows is about
// nothing the user sees.
func TestLateAnswer(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		answer := make(chan struct{})
		f.servers[""].Answer(api.MethodCloseCheck, func(json.RawMessage) (any, string) {
			<-answer
			return api.CloseCheck{Programs: []string{"vim"}}, ""
		})
		f.model.closeTabID(tabID)
		f.goTo("one")
		f.panes()
		close(answer)
		f.settle()
		if f.model.pop != nil {
			t.Error("a question about the other machine opened")
		}
		f.goTo("")
		if f.model.pop != nil {
			t.Error("the question opened on the way back")
		}
	})
}

// A key held down while another machine takes the screen stays that of the first.
func TestHeldKeyStaysOnItsMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		x := tea.Key{Code: 'x', Text: "x"}
		f.send(tea.KeyReleaseMsg{Code: 'y'}) // the terminal reports releases
		f.settle()
		f.quiet()
		f.send(tea.KeyPressMsg(x))
		f.goTo("one")
		if got := f.got(""); len(got) != 2 || !strings.Contains(got[1], `"action":2`) {
			t.Errorf("got %q", got)
		}
		repeat := x
		repeat.IsRepeat = true
		f.send(tea.KeyPressMsg(repeat), tea.KeyReleaseMsg(x))
		f.wants("one")
	})
}

// An image that is still being read when another machine takes the screen goes
// nowhere, and neither does what was typed behind it.
func TestImageStaysOnItsMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one", "two")
		f.model.image.read = func() ([]byte, error) { return []byte(somePNG), nil }
		f.goTo("one")
		var read tea.Cmd
		f.send(does(func(m *Model) {
			m.pasteInto(firstPane, "")
			read, m.later = m.later[len(m.later)-1], nil
		}))
		f.send(tea.KeyPressMsg{Code: 'x', Text: "x"})
		f.goTo("two")
		f.quiet()
		f.send(read())
		f.wants("one")
		f.wants("two")
		f.goTo("one")
		f.quiet()
		f.send(tea.KeyPressMsg{Code: 'x', Text: "x"})
		f.wants("one", f.x())
	})
}

func TestLostMachineKeepsItsPicture(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.goTo("one")
		f.show("one", "last picture")
		x, y := f.find("area:files")
		pane, row := f.find("pane:" + secondPane)

		f.refuse["one"] = errors.New("no \x1b[31mroute")
		f.servers["one"].Close()
		f.settle()
		f.sees("last picture", true)
		f.sees("No connection to one, trying again.", true)
		if f.model.err != nil {
			t.Fatal(f.model.err)
		}
		f.send(keys("a", "ctrl+b", "%", "esc", "ctrl+b", "c")...)
		f.send(tea.PasteMsg{Content: "pasted"})
		f.tap(x, y)
		f.tap(pane, row)
		f.settle()
		if f.model.pop != nil || f.model.areaHasKeys() {
			t.Error("the machine that is gone took input")
		}
		f.send(keys("ctrl+b", "?")...)
		if f.model.pop == nil {
			t.Error("the list of the keys does not open")
		}
		f.send(keys("esc")...)

		f.pass(time.Second)
		f.sees("no [31mroute", true) // as text
		delete(f.refuse, "one")
		f.pass(3 * time.Second)
		f.sees("No connection", false)
		f.show("one", "new picture")
		f.sees("new picture", true)
		f.wants("one", "git.clones ") // nothing of what was typed meanwhile
		f.send(keys("x")...)
		f.wants("one", f.x())
	})
}

// What only the terminal knows reaches every connection that comes to show.
func TestNewConnectionLearnsAboutTheTerminal(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.send(tea.BackgroundColorMsg{Color: ansi.BasicColor(0)}, tea.BlurMsg{})
		asked := func() (theme, blurred bool) {
			f.settle()
			for _, r := range f.servers["one"].Requests() {
				theme = theme || r.Method == api.MethodClientTheme && strings.Contains(r.Params, "background")
				blurred = blurred || r.Method == api.MethodClientFocus && strings.Contains(r.Params, "false")
			}
			return theme, blurred
		}
		f.goTo("one")
		if theme, blurred := asked(); !theme || !blurred {
			t.Errorf("after the switch: colors %t, focus %t", theme, blurred)
		}
		f.servers["one"].Close()
		f.pass(time.Second)
		if theme, blurred := asked(); !theme || !blurred {
			t.Errorf("after the return: colors %t, focus %t", theme, blurred)
		}
	})
}

func TestAHangingMachineDoesNotHoldUpTheScreen(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one", "two")
		f.goTo("two")
		f.servers["one"].Hang()
		f.quiet()
		for range 30 {
			start := time.Now()
			f.send(keys("x")...)
			f.wants("two", f.x())
			f.show("two", "echo")
			f.sees("echo", true)
			if took := time.Since(start); took != 0 {
				t.Fatalf("the echo took %v", took)
			}
			f.pass(time.Second)
		}
		if f.model.away() {
			t.Error("the machine that answers is away")
		}
	})
}

func TestUnsavedWorkBeforeASwitch(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.send(does(func(m *Model) {
			m.openTab(api.TabOpen{Kind: state.KindFiles, Space: spaceID}, nil)
		}))
		f.settle()
		area := f.areas[0]
		switches := does(func(m *Model) { m.showMachine(f.id("one"), destination{}) })
		here := func(want bool) {
			t.Helper()
			f.settle()
			if got := f.model.machine.now.ID == machines.Own; got != want {
				t.Errorf("this machine shows: %t, want %t", got, want)
			}
		}
		area.work = WorkPending
		f.send(switches)
		here(true)
		area.work = WorkStored
		f.send(wakeMsg{})
		here(false)

		f.goTo("")
		area = f.areas[len(f.areas)-1]
		area.work = WorkAtRisk
		f.send(switches)
		f.sees("Unsaved changes cannot be kept", true)
		f.send(keys("enter")...) // cancels
		here(true)
		f.send(switches)
		f.send(keys("tab", "enter")...)
		here(false)
	})
}

func TestMachineGoesAwayForGood(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.goTo("one")
		f.opened().work = WorkAtRisk
		if _, err := remote.SetEnabled(f.layout, "one", false); err != nil {
			t.Fatal(err)
		}
		f.pass(2 * time.Second)
		if f.model.machine.now.ID != machines.Own || f.model.away() {
			t.Fatalf("%q shows", f.model.machine.now.Name)
		}
		f.sees("No longer on one", true)
		f.sees("Unsaved changes there are lost.", true)
	})
}

func TestEndOfTheOwnServer(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t)
		f.servers[""].Close()
		f.settle()
		if !f.model.done || !errors.Is(f.model.err, client.ErrClosed) {
			t.Errorf("alone: ended %t with %v", f.model.done, f.model.err)
		}
	})
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.refuse[""] = errors.New("it does not run")
		f.servers[""].Close()
		f.pass(time.Minute)
		if f.model.done || !f.model.away() {
			t.Fatalf("with another machine: ended %t with %v", f.model.done, f.model.err)
		}
		f.sees("No connection to this machine", true)
		f.goTo("one")
		f.quiet()
		f.send(keys("x")...)
		f.wants("one", f.x())
		f.send(keys("ctrl+b", "q")...)
		if !f.model.done || f.model.err != nil {
			t.Errorf("detaching: ended %t with %v", f.model.done, f.model.err)
		}
	})
}

// The last space of another machine leads back here.
func TestLastSpaceElsewhere(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.goTo("one")
		f.servers["one"].Change(func(s *state.Session) { _ = s.CloseSpace(spaceID) })
		f.settle()
		if f.model.done || f.model.machine.now.ID != machines.Own {
			t.Errorf("%q shows, ended %t", f.model.machine.now.Name, f.model.done)
		}
		f.servers[""].Change(func(s *state.Session) { _ = s.CloseSpace(spaceID) })
		f.settle()
		if !errors.Is(f.model.err, ErrNoSpace) {
			t.Errorf("got %v", f.model.err)
		}
	})
}

func TestAgentsElsewhere(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		say := func(target, status string) {
			f.servers[target].Describe(api.Pane{ID: secondPane, Status: api.StatusRunning, Agent: "claude", AgentStatus: status})
			f.settle()
			f.send(alertTick{})
		}
		toast := func() string {
			_, lines := f.model.toastBox(f.model.layout().panes)
			return strings.Join(lines, " | ")
		}
		say("", api.AgentWorking)
		say("one", api.AgentWorking)
		if got := toast(); got != "" {
			t.Errorf("told %q", got)
		}
		say("one", api.AgentBlocked) // the tab with this id is on the screen here
		if got := toast(); !strings.Contains(got, "needs attention") || !strings.Contains(got, "one · on one") {
			t.Errorf("told %q", got)
		}
		if m := f.model.machines()[1]; m.Client.Pane(secondPane).AgentStatus != api.AgentBlocked || m.State != machines.Connected {
			t.Errorf("the state of the machine is %v", m)
		}
		f.quiet()
		f.send(does((*Model).openToast))
		f.settle()
		if f.model.machine.now.Target != "one" || f.model.client.Focused() != secondPane {
			t.Errorf("pane %s of %q shows", f.model.client.Focused(), f.model.machine.now.Target)
		}
		f.wants("")
	})
}

func TestBackgroundStaysOutOfTheTerminal(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.servers["one"].Copy(firstPane, "secret")
		f.servers["one"].Ring(firstPane)
		f.servers["one"].Notification(api.Notification{ID: 7, NotificationShow: api.NotificationShow{Title: "look"}})
		f.settle()
		if len(f.copies) != 0 || f.bells != 0 {
			t.Errorf("copied %q, rang %d times", f.copies, f.bells)
		}
		f.sees("look", false)
		f.wants("one", `notification.answer {"id":7,"reason":"`+api.NotifyNoClient+`"}`)
		f.goTo("one")
		if len(f.copies) != 0 || f.bells != 0 {
			t.Errorf("after the switch: copied %q, rang %d times", f.copies, f.bells)
		}
		f.servers["one"].Copy(firstPane, "wanted")
		f.settle()
		if len(f.copies) != 1 {
			t.Errorf("copied %q", f.copies)
		}
	})
}

func TestLoginNeeded(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.refuse["one"] = &remote.Error{Target: "one", Kind: remote.ErrAuthRequired}
		f.servers["one"].Close()
		f.pass(time.Second)
		f.goTo("one")
		f.sees("A login is needed for one.", true)
		delete(f.refuse, "one")
		f.pass(time.Hour)
		if !f.model.away() {
			t.Fatal("it was tried without being asked to")
		}
		f.send(does(func(m *Model) { m.reconnectMachine(f.id("one")) }))
		f.settle()
		if f.model.away() {
			t.Error("still away")
		}
		f.sees("on one", true)
	})
}

// What is wrong in the settings of a machine is told once, when it first shows.
func TestProblemsOfAnotherMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.servers["one"].Problems("config.yaml: theme is unknown")
		f.sees("theme is unknown", false)
		f.goTo("one")
		f.sees("theme is unknown", true)
		f.goTo("")
		f.sees("theme is unknown", false)
		f.goTo("one")
		f.sees("theme is unknown", false)
	})
}

// Commands of an area of one machine bring nothing to that of another.
func TestAreaMessagesStayWithTheirMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.opened()
		of := f.model.activeArea()
		f.areas[0].text = ""
		bring := func() {
			load := func() tea.Msg { return loadedMsg{"Files loaded"} }
			for _, cmd := range of.brings(tea.Batch(load, load))().(tea.BatchMsg) {
				f.send(cmd())
			}
		}
		bring()
		if f.areas[0].text == "" {
			t.Error("the area did not get its message")
		}
		host := areaHost{f.model, of}
		f.goTo("one")
		f.opened().text = ""
		bring()
		host.Ask(Question{Title: "Late?"})
		host.Copy("late")
		if f.areas[1].text != "" || f.model.pop != nil || f.model.clip != "" {
			t.Error("the area of another machine reached this one")
		}
	})
}

// The views of a machine wait with what is in them while another one shows, also for a new connection.
func TestViewsStayWithTheirMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one", "two")
		own := f.opened()
		own.work = WorkAtRisk
		f.goTo("one") // without a question, for nothing is lost
		there := f.model.activeArea()
		if there != nil {
			t.Error("the view has the keyboard on the other machine")
		}
		if len(f.areas) != 2 || f.areas[1].client != f.model.client.Client || f.model.unsaved("") != WorkNone {
			t.Fatalf("%d areas", len(f.areas))
		}
		f.areas[1].work = WorkAtRisk
		f.goTo("")
		if len(f.areas) != 2 || f.model.areaView(state.KindFiles).Area != Area(own) || f.model.unsaved("") != WorkAtRisk {
			t.Error("the view is not back")
		}
		own.work = WorkNone
		f.send(does((*Model).detach))
		f.sees("Unsaved changes cannot be kept", true) // those on the other machine
		f.send(keys("esc")...)

		f.servers["one"].Close()
		f.pass(3 * time.Second)
		f.goTo("one")
		if len(f.areas) != 2 || f.areas[1].client != f.model.client.Client {
			t.Error("the view has not come to the new connection")
		}
		f.goTo("two")
		if _, err := remote.SetEnabled(f.layout, "one", false); err != nil {
			t.Fatal(err)
		}
		f.pass(2 * time.Second)
		f.sees("Unsaved changes there are lost.", true)
		if f.model.parkedWork("") != WorkNone {
			t.Error("work of a machine that is gone is left")
		}
	})
}
