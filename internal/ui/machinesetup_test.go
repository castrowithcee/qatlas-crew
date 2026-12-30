package ui

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// far is how another machine behaves in these tests, and what was done to it.
type far struct {
	in       remote.Install
	fails    map[string]error // by step
	hangs    string           // the step that goes on until it is cancelled
	alone    bool             // ssh shares no connection
	sessions []string

	done    []string // the steps that change something
	configs []string // targets reached with a file of their own
	ended   bool     // the step that hung was cancelled
	newHost bool     // the login was to ask about the host key
}

// farHost is the way to a far machine.
type farHost struct {
	*far
	f      *fleet
	target string
}

func (h farHost) step(ctx context.Context, name string) error {
	if h.hangs == name {
		<-ctx.Done()
		h.ended = true
		return ctx.Err()
	}
	return h.fails[name]
}

func (h farHost) Detect(ctx context.Context) (remote.Install, error) {
	return h.in, h.step(ctx, "detect")
}

func (h farHost) Deliver(ctx context.Context, in remote.Install, d *remote.Delivery, _ func(done, total int64)) error {
	if _, _, err := d.Load(ctx, nil); err != nil {
		return err
	}
	if err := h.step(ctx, "deliver"); err != nil {
		return err
	}
	h.done = append(h.done, "deliver "+h.target)
	h.in.State, h.in.Version = remote.Managed, d.Label
	return nil
}

func (h farHost) Sessions(ctx context.Context) ([]string, error) {
	return h.sessions, h.step(ctx, "sessions")
}

func (h farHost) Restart(ctx context.Context, _ remote.Install, name string) error {
	if err := h.step(ctx, "restart"); err != nil {
		return err
	}
	h.done = append(h.done, "restart "+name)
	return nil
}

func (h farHost) Connect(ctx context.Context, name string, _ ...string) (*proto.Conn, error) {
	if err := h.step(ctx, "connect"); err != nil {
		return nil, err
	}
	h.done = append(h.done, "start "+name)
	return h.f.serve(h.target), nil
}

func (h farHost) CopyCommand() string { return remote.Command("", "", h.target) }

func (h farHost) Shares() bool { return !h.alone }

func (h farHost) Login(newHost bool) (command, env []string, err error) {
	h.newHost = newHost
	return []string{"ssh", "--", h.target, "exit"}, []string{"SSH_ASKPASS_REQUIRE=never"}, nil
}

// among is a fleet that can be set up. All targets but the saved ones behave as
// the result.
func among(t *testing.T, targets ...string) (*fleet, *far) {
	f := newFleet(t, targets...)
	h := &far{in: remote.Install{OS: "linux", Arch: "amd64", State: remote.Missing, Path: "/home/me/.local/bin/qcrew"}, fails: map[string]error{}}
	f.model.side.Setup = &Setup{Layout: f.layout,
		Host: func(target, file string) SetupHost {
			if file != "" {
				h.configs = append(h.configs, target+" "+file)
			}
			return farHost{h, f, target}
		},
		Wanted: func(_ context.Context, in remote.Install) (*remote.Delivery, error) {
			if in.Version == "v2" {
				return nil, h.fails["wanted"]
			}
			return &remote.Delivery{Label: "v2", Load: func(context.Context, func(done, total int64)) ([]byte, map[string][]byte, error) {
				return []byte("program"), nil, nil
			}}, h.fails["wanted"]
		}}
	return f, h
}

func (f *fleet) dialog() *dialog {
	f.t.Helper()
	d, ok := f.model.pop.(*dialog)
	if !ok {
		f.t.Fatalf("no dialog, but %T\n%s", f.model.pop, f.screen())
	}
	return d
}

// says wants the open dialog to say something.
func (f *fleet) says(want ...string) {
	f.t.Helper()
	d := f.dialog()
	all := d.title + "\n" + strings.Join(d.lines, "\n")
	for _, w := range want {
		if !strings.Contains(all, w) {
			f.t.Errorf("the dialog says\n%s\nwithout %q", all, w)
		}
	}
}

func (f *fleet) clickText(label string) {
	f.t.Helper()
	lines := strings.Split(f.screen(), "\n")
	for y := len(lines) - 1; y >= 0; y-- {
		if at := strings.LastIndex(lines[y], label); at >= 0 {
			f.tap(f.model.method.StringWidth(lines[y][:at]), y)
			f.settle()
			return
		}
	}
	f.t.Fatalf("nothing reads %q:\n%s", label, f.screen())
}

// heading clicks a heading beside its arrow.
func (f *fleet) heading(id string) {
	f.t.Helper()
	x, y := f.find(id)
	f.tap(x+5, y)
	f.settle()
}

// machinesPage opens the settings of the machines from a heading.
func (f *fleet) machinesPage() {
	f.t.Helper()
	f.rightClick("host:")
	f.choose("Machines")
	f.settle()
}

func (f *fleet) presses(button string) {
	f.t.Helper()
	i := slices.Index(f.dialog().buttons, button)
	if i < 0 {
		f.t.Fatalf("no button %q in %q", button, f.dialog().buttons)
	}
	f.pass(time.Second) // else it is a double click
	f.on("choice:" + string(rune('0'+i)))
	f.settle()
}

func (f *fleet) saved() []remote.Machine {
	f.t.Helper()
	all, err := remote.Machines(f.layout)
	if err != nil {
		f.t.Fatal(err)
	}
	return all
}

// add adds a machine as far as the first answer.
func (f *fleet) add(target string) {
	f.t.Helper()
	f.machinesPage()
	f.clickText("+ Add machine")
	user, address, found := strings.Cut(target, "@")
	if !found {
		address, user = user, ""
	}
	f.typeText(address)
	f.send(keys("tab")...)
	f.typeText(user)
	f.send(keys("enter")...)
	f.settle()
}

// login returns the parameters of the tab that asks for the password.
func (f *fleet) login() api.TabCreate {
	f.t.Helper()
	var tab api.TabCreate
	got := f.got("")
	i := slices.IndexFunc(got, func(r string) bool { return strings.HasPrefix(r, api.MethodTabCreate) })
	if i < 0 {
		f.t.Fatalf("no tab was opened, but %q", got)
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(got[i], api.MethodTabCreate)), &tab); err != nil {
		f.t.Fatal(err)
	}
	return tab
}

// endLogin ends the program of the last tab here.
func (f *fleet) endLogin() {
	f.servers[""].Change(func(s *state.Session) {
		tabs := s.Spaces[0].Tabs
		if err := s.CloseTab(tabs[len(tabs)-1].ID); err != nil {
			f.t.Error(err)
		}
	})
	f.settle()
}

func auth(target string) error { return &remote.Error{Target: target, Kind: remote.ErrAuthRequired} }

func TestAddMachineAndUseIt(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, h := among(t, "one")
		h.fails["detect"] = auth("dev@build")
		f.add("dev@build")
		f.says("Sign in to build", "never sees")
		f.quiet()
		f.presses("Open tab")
		tab := f.login()
		want, err := remote.Held([]string{"ssh", "--", "ssh://dev@build", "exit"})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(tab.Command, want) || !tab.Focus || tab.Name != "Sign in to build" {
			t.Errorf("the tab is %+v", tab)
		}
		if f.model.pop != nil {
			t.Error("something covers the tab")
		}

		f.endLogin() // without a login
		f.says("ssh needs you to log in", "never sees")
		f.presses("Open tab")
		delete(h.fails, "detect")
		f.endLogin()
		f.says("Install qcrew on build?", "build needs its own qcrew", "For: Linux (amd64)", "v2", "Target: ssh://dev@build", h.in.Path)
		f.snapshot("machines_install")
		f.presses("Install")
		if want := []string{"deliver ssh://dev@build", "start default"}; !slices.Equal(h.done, want) {
			t.Errorf("did %q, want %q", h.done, want)
		}
		f.sees("build is added", true)
		f.pass(2 * time.Second)
		f.sees("build is connected", true)
		f.goTo("ssh://dev@build")
		f.quiet()
		f.send(keys("x")...)
		f.wants("ssh://dev@build", f.x())
	})
}

func TestNothingIsInstalledUnasked(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, h := among(t, "one")
		for _, no := range []string{"enter", "esc"} { // enter comes easily after the address
			f.add("dev@build")
			f.says("Install qcrew")
			f.send(keys(no)...)
			f.settle()
			f.send(keys("esc")...)
		}
		if len(h.done) != 0 || len(f.saved()) != 1 {
			t.Errorf("did %q, saved %v", h.done, f.saved())
		}

		// An older qcrew can stay as it is.
		h.in.State, h.in.Version, h.sessions = remote.Managed, "v1", []string{"work"}
		f.add("dev@build")
		f.says("Update qcrew on build?", "v2 instead of v1")
		f.presses("Keep it")
		if !slices.Equal(h.done, []string{"start work"}) || len(f.saved()) != 2 || f.saved()[1].Session != "work" {
			t.Errorf("did %q, saved %v", h.done, f.saved())
		}
	})
}

// The questions name the system of the other machine, not that of this one.
func TestSetupNamesTheOtherSystem(t *testing.T) {
	for goos, name := range map[string]string{"linux": "Linux", "darwin": "macOS", "windows": "Windows"} {
		inBubble(t, func(t *testing.T) {
			f, h := among(t, "one")
			h.in.OS, h.in.Arch = goos, "arm64"
			f.add("dev@build")
			f.says("build needs its own qcrew", "downloads the version for that system", "For: "+name+" (arm64)")
			f.presses("Cancel")
			f.send(keys("esc")...)

			h.in.State, h.in.Version = remote.Managed, "v1"
			f.add("dev@build")
			f.says("does not fit the one on this computer", "takes the place of the one there", "For: "+name+" (arm64)")
			f.presses("Keep it")
		})
	}
}

func TestRestartOnlyWithConsent(t *testing.T) {
	for _, c := range []struct {
		button string
		want   []string
	}{
		{"Not now", []string{"deliver ssh://dev@build", "start one"}},
		{"Restart", []string{"deliver ssh://dev@build", "restart one", "restart two", "start one"}},
	} {
		inBubble(t, func(t *testing.T) {
			f, h := among(t, "one")
			h.in.State, h.in.Version, h.sessions = remote.Managed, "v1", []string{"one", "two"}
			f.add("dev@build")
			f.presses("Update")
			f.says("Restart qcrew on build?", "one, two")
			f.presses(c.button)
			f.says("Which session?")
			f.presses("one")
			if !slices.Equal(h.done, c.want) {
				t.Errorf("did %q, want %q", h.done, c.want)
			}
		})
	}
}

func TestFailureOfEveryStep(t *testing.T) {
	for _, c := range []struct {
		step, version string
		press         []string
		done          []string
	}{
		{step: "detect"},
		{step: "wanted"},
		{step: "deliver", press: []string{"Install"}},
		{step: "sessions", version: "v2"},
		{step: "connect", version: "v2"},
		{step: "restart", version: "v1", press: []string{"Update", "Restart"}, done: []string{"deliver ssh://dev@build"}},
	} {
		t.Run(c.step, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f, h := among(t, "one")
				if c.version != "" {
					h.in.State, h.in.Version = remote.Managed, c.version
				}
				if c.step == "restart" {
					h.sessions = []string{"work"}
				}
				h.fails[c.step] = errors.New("it is \x1b[31mbroken")
				f.add("dev@build")
				for _, button := range c.press {
					f.presses(button)
				}
				f.says("it is [31mbroken")
				if !slices.Equal(h.done, c.done) || len(f.saved()) != 1 {
					t.Errorf("did %q, saved %v", h.done, f.saved())
				}
				if c.step == "restart" {
					return
				}
				delete(h.fails, c.step)
				h.in.State, h.in.Version = remote.Managed, "v2"
				f.presses("Try again")
				if len(f.saved()) != 2 {
					t.Error("it does not go on from there")
				}
			})
		})
	}
}

func TestCancelEndsTheWork(t *testing.T) {
	for _, step := range []string{"detect", "deliver", "connect"} {
		for _, quit := range []bool{false, true} {
			inBubble(t, func(t *testing.T) {
				f, h := among(t, "one")
				h.hangs = step
				if step == "connect" {
					h.in.State, h.in.Version = remote.Managed, "v2"
				}
				f.add("dev@build")
				if step == "deliver" {
					f.presses("Install")
				}
				if d := f.dialog(); !slices.Equal(d.buttons, []string{"Cancel"}) || h.ended {
					t.Fatalf("%s: the dialog is %q %q", step, d.title, d.buttons)
				}
				f.show("", "it goes on") // the screen is not held up
				if quit {
					f.all.Close() // waits for the work
				} else {
					f.presses("Cancel")
				}
				if !h.ended || len(h.done) != 0 || len(f.saved()) != 1 {
					t.Errorf("%s: ended %t, did %q, saved %v", step, h.ended, h.done, f.saved())
				}
			})
		}
	}
}

func TestNamesOfNewMachines(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, h := among(t, "build")
		h.in.State, h.in.Version = remote.Managed, "v2"
		f.add("dev@build")
		f.says("already exists")
		f.typeText("er")
		f.send(keys("enter")...)
		f.settle()
		if all := f.saved(); len(all) != 2 || all[1].Name != "builder" || all[1].Target != "ssh://dev@build" {
			t.Errorf("saved %v", all)
		}
	})
}

func TestSignInToASavedMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one")
		f.lose("one", auth("one"))
		f.heading("host:" + f.id("one"))
		f.says("Sign in to one")
		f.presses("Open tab")
		if f.model.machine.now.ID != machines.Own {
			t.Fatal("the tab does not show")
		}
		f.login()
		f.endLogin()
		f.says("Sign in to one", "ssh needs you to log in") // still
		f.presses("Open tab")
		delete(f.refuse, "one")
		f.endLogin()
		if f.model.away() || f.model.machine.now.ID != machines.Own {
			t.Error("the user is not where the tab was")
		}
		if v, _ := f.model.viewOf(f.id("one")); v.State != machines.Connected {
			t.Error("it did not connect")
		}
		f.sees("one is connected", true)
	})
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one")
		f.goTo("one")
		f.lose("one", auth("one"))
		f.heading("host:" + f.id("one"))
		f.presses("Open tab")
		delete(f.refuse, "one")
		f.endLogin()
		if f.model.away() || f.model.machine.now.Target != "one" {
			t.Error("it did not go back to the machine")
		}
	})
}

func TestSignInOutsideAndHostKeys(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, h := among(t, "one")
		host := "host:" + f.id("one")
		h.alone = true
		f.lose("one", auth("one"))
		f.heading(host)
		f.says("outside of qcrew", "ssh -- one")
		delete(f.refuse, "one")
		f.presses("Try again")
		f.sees("one is connected", true)

		h.alone = false
		f.lose("one", &remote.Error{Target: "one", Kind: remote.ErrHostKeyUnknown})
		f.heading(host)
		f.says("fingerprint")
		f.presses("Open tab")
		if !h.newHost {
			t.Error("ssh does not ask about the host key")
		}
		f.refuse["one"] = &remote.Error{Target: "one", Kind: remote.ErrHostKeyChanged}
		f.endLogin()
		f.says("can be an attack")
		if slices.Contains(f.dialog().buttons, "Open tab") {
			t.Error("a changed host key can be accepted")
		}
	})
}

// Without a shared connection the tab only serves to accept the key.
func TestNewHostKeyWithoutASharedConnection(t *testing.T) {
	unknown := &remote.Error{Target: "two", Kind: remote.ErrHostKeyUnknown}
	start := func(t *testing.T) (*fleet, *far) {
		f, h := among(t, "one")
		h.alone, h.in.State, h.in.Version = true, remote.Managed, "v2"
		h.fails["detect"] = unknown
		f.add("two")
		f.says("Sign in to two", "fingerprint")
		if text := strings.Join(f.dialog().lines, "\n"); strings.Contains(text, "password") {
			t.Errorf("a password is announced: %s", text)
		}
		f.presses("Open tab")
		if f.login(); !h.newHost {
			t.Error("ssh does not ask about the host key")
		}
		return f, h
	}
	inBubble(t, func(t *testing.T) { // accepted, with an agent
		f, h := start(t)
		delete(h.fails, "detect")
		f.endLogin()
		if all := f.saved(); len(all) != 2 || all[1].Target != "ssh://two" {
			t.Errorf("saved = %+v", all)
		}
	})
	inBubble(t, func(t *testing.T) { // accepted, but ssh would ask for a password
		f, h := start(t)
		h.fails["detect"] = auth("two")
		f.endLogin()
		f.says("outside of qcrew", "ssh agent")
		if slices.Contains(f.dialog().buttons, "Open tab") {
			t.Error("a login that does not last is offered")
		}
	})
	inBubble(t, func(t *testing.T) { // not accepted
		f, _ := start(t)
		f.endLogin()
		f.says("the host key is not known yet", "fingerprint")
		if len(f.saved()) != 1 {
			t.Error("it was added")
		}
	})
	inBubble(t, func(t *testing.T) { // changed
		f, h := start(t)
		h.fails["detect"] = &remote.Error{Target: "two", Kind: remote.ErrHostKeyChanged}
		f.endLogin()
		f.says("can be an attack")
		if slices.Contains(f.dialog().buttons, "Open tab") {
			t.Error("a changed host key can be accepted")
		}
	})
}

func TestReconnectTellsWhyItFailed(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one")
		f.lose("one", errors.New("no route"))
		f.rightClick("host:" + f.id("one"))
		f.choose("Reconnect")
		f.says("No connection to one", "no route")
	})
}

// The machine of the dialog is gone or another one before the user agrees.
func TestSetupStaysWithItsTarget(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, h := among(t, "one", "two")
		id := f.id("one")
		h.in.State, h.in.Version = remote.Managed, "v1"
		f.lose("one", &remote.Error{Target: "one", Kind: remote.ErrNotInstalled})
		f.rightClick("host:" + id)
		f.choose(setUpLabel)
		f.says("Update qcrew on one?", "Target: one")
		if _, err := remote.Rename(f.layout, id, "other"); err != nil {
			t.Fatal(err)
		}
		f.pass(2 * time.Second)
		f.says("Target: one")
		if _, err := remote.Remove(f.layout, id); err != nil {
			t.Fatal(err)
		}
		if _, err := remote.Add(f.layout, "one", "elsewhere", ""); err != nil {
			t.Fatal(err)
		}
		f.pass(2 * time.Second)
		if f.model.pop != nil || len(h.done) != 0 {
			t.Errorf("%T is open, did %q", f.model.pop, h.done)
		}
	})
	inBubble(t, func(t *testing.T) {
		f, h := among(t, "one")
		h.in.State, h.in.Version = remote.Managed, "v1"
		f.lose("one", &remote.Error{Target: "one", Kind: remote.ErrNotInstalled})
		f.machinesPage()
		f.clickText(setUpLabel)
		delete(f.refuse, "one")
		f.presses("Update")
		f.pass(time.Second)
		if !slices.Equal(h.done, []string{"deliver one"}) {
			t.Errorf("did %q", h.done)
		}
		if v, _ := f.model.viewOf(f.id("one")); v.State != machines.Connected {
			t.Error("it did not connect")
		}
		if _, ok := f.model.pop.(*settingsPage); !ok {
			t.Errorf("the settings gave way to %T", f.model.pop)
		}
	})
}

// qcrew there is new enough already, but its server is still the one before.
func TestRestartWithoutAnInstallation(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, h := among(t, "one")
		h.in.State, h.in.Version, h.sessions = remote.Managed, "v2", []string{"default"}
		f.lose("one", &remote.Error{Target: "one", Kind: remote.ErrOtherVersion})
		f.rightClick("host:" + f.id("one"))
		f.choose(setUpLabel)
		f.says("nothing to install", "may still run an older version: default")
		delete(f.refuse, "one")
		f.presses("Restart")
		f.sees("one is connected", true)
		if !slices.Equal(h.done, []string{"restart default"}) {
			t.Errorf("did %q", h.done)
		}

		h.sessions = nil
		f.lose("one", &remote.Error{Target: "one", Kind: remote.ErrOtherVersion})
		f.rightClick("host:" + f.id("one"))
		f.choose(setUpLabel)
		f.says("nothing to install", "update qcrew on this machine")
	})
}

func TestMachinesInTheSettings(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one", "two", "three")
		f.lose("one", auth("one"))
		f.lose("two", errors.New("no route"))
		f.machinesPage()
		f.snapshot("settings_machines")
		f.more("three")
		if got := f.labels(); !slices.Equal(got, []string{"Reconnect", "Rename", "Remove"}) {
			t.Errorf("the menu has %q", got)
		}
		f.sees("● three  connected", true) // the page stays in sight
		f.snapshot("settings_machines_more")
		f.send(keys("esc")...)
		if f.page().section != machinesSection {
			t.Error("the menu does not lead back to the page")
		}
		f.more("three")
		f.choose("Rename")
		f.typeText("half")
		f.send(keys("enter")...)
		f.pass(2 * time.Second)
		f.sees("● threehalf  connected, 1 space", true)
		f.more("threehalf")
		f.choose("Rename")
		f.send(keys("backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")...)
		f.typeText("two")
		f.send(keys("enter")...)
		f.settle()
		f.says("Not renamed", "already exists")
	})
}

func TestLeaveAMachineOutOfAutomaticUpdates(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one")
		auto := true
		f.model.side.Setup.AutoUpdates = func() bool { return auto }
		f.machinesPage()
		toggle := func(label string, left bool) {
			t.Helper()
			f.more("one")
			f.choose(label)
			f.pass(2 * time.Second)
			if f.saved()[0].NoAutoUpdate != left {
				t.Errorf("left out: %t", !left)
			}
			f.sees("connected, 1 space, not updated automatically", left)
		}
		toggle("Do not update automatically", true)
		toggle("Update automatically", false)
		auto = false
		f.more("one")
		if got := f.labels(); !slices.Equal(got, []string{"Reconnect", "Rename", "Remove"}) {
			t.Errorf("the menu has %q", got)
		}
	})
}

// more opens the menu of a machine on the page.
func (f *fleet) more(name string) { f.control(name, "More") }

// control clicks a control in the row of a machine.
func (f *fleet) control(name, label string) {
	f.t.Helper()
	f.pass(time.Second) // else it is a double click
	n, row := 0, -1
	for _, it := range f.page().layout(f.model).items {
		for _, c := range it.controls {
			if it.label == name && c.label == label {
				row = n
			}
			n++
		}
	}
	if row < 0 {
		f.t.Fatalf("no %q for %s:\n%s", label, name, f.screen())
	}
	f.on("setting:" + strconv.Itoa(row))
	f.settle()
}

func TestSwitchMachinesOffAndOn(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one", "two")
		id := f.id("one")
		f.quiet()
		f.machinesPage()
		f.control("one", "● on")
		f.pass(2 * time.Second)
		listed := func(id string) bool { _, ok := f.model.viewOf(id); return ok } // in the sidebar
		if f.saved()[0].Enabled || listed(id) || !listed(f.id("two")) {
			t.Error("the wrong machines are in the sidebar")
		}
		f.sees("○ one  switched off, not in the sidebar", true)
		f.snapshot("settings_machines_off")
		if got := f.got("one"); slices.ContainsFunc(got, func(r string) bool { return strings.Contains(r, "close") || strings.Contains(r, "stop") }) {
			t.Errorf("the machine was asked for %q", got)
		}
		f.more("one")
		if got := f.labels(); !slices.Equal(got, []string{"Rename", "Remove"}) {
			t.Errorf("the menu has %q", got)
		}
		f.choose("Rename")
		f.typeText("half")
		f.send(keys("enter")...)
		f.pass(2 * time.Second)
		f.control("onehalf", "○ off")
		f.pass(2 * time.Second)
		if !f.saved()[0].Enabled || !listed(id) {
			t.Error("it is not back")
		}
		f.sees("● onehalf  connected", true)

		// Changed by a command.
		if _, err := remote.SetEnabled(f.layout, "two", false); err != nil {
			t.Fatal(err)
		}
		f.pass(2 * time.Second)
		f.sees("○ two  switched off", true)
		f.send(tea.WindowSizeMsg{Width: 40, Height: 40})
		f.snapshot("settings_machines_off_narrow")
		f.control("two", "○ off")
		f.pass(2 * time.Second)
		f.sees("● two", true)
	})
}

func TestSwitchOffTheMachineThatShows(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one")
		f.goTo("one")
		f.machinesPage()
		f.control("one", "● on")
		f.pass(2 * time.Second)
		if f.model.machine.now.ID != machines.Own || f.page().section != machinesSection {
			t.Error("this machine does not show behind the page")
		}
	})
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one")
		f.goTo("one")
		f.opened().work = WorkAtRisk
		f.machinesPage()
		f.control("one", "● on")
		f.says(`Switch off "one"?`, "Unsaved changes there are lost.")
		f.presses("Cancel")
		if !f.saved()[0].Enabled || f.model.machine.now.Target != "one" {
			t.Error("switched off without consent")
		}
		f.control("one", "● on")
		f.presses("Switch off")
		f.pass(2 * time.Second)
		if f.saved()[0].Enabled || f.model.machine.now.ID != machines.Own {
			t.Error("it is still on")
		}
	})
}

// What happens to the machine elsewhere closes its menu and not the page.
func TestMachinesPageStaysWhenAMachineGoes(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one", "two")
		f.goTo("two")
		f.machinesPage()
		f.more("one")
		if _, err := remote.Remove(f.layout, "one"); err != nil {
			t.Fatal(err)
		}
		f.pass(2 * time.Second)
		f.page()
		f.more("two")
		if _, err := remote.SetEnabled(f.layout, "two", false); err != nil {
			t.Fatal(err)
		}
		f.pass(2 * time.Second)
		f.page()
		f.sees("○ two  switched off", true)
	})
}

// A key brings back what the wheel has moved out of sight, the next one presses it.
func TestMenuOfAMachineOutOfSight(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one", "two", "three", "four", "five", "six", "seven")
		f.machinesPage()
		f.more("one")
		f.send(keys("esc")...)
		f.send(does(func(m *Model) { f.page().scroll(m, 12) }))
		f.sees("● one", false)
		f.send(keys("enter")...)
		f.sees("● one", true)
		if f.model.pop == f.page() {
			f.send(keys("enter")...)
		}
		if c, ok := f.model.pop.(*contextMenu); !ok || c.menu.X == 0 {
			t.Errorf("the menu is not at the machine: %+v", c)
		}
	})
}

func TestMachinesPageWithoutMachines(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t)
		f.send(does((*Model).openMachines))
		f.snapshot("settings_machines_none")
	})
}

func TestRemoveWhileInUse(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one")
		f.goTo("one")
		f.quiet()
		f.rightClick("host:" + f.id("one"))
		f.choose("Remove")
		f.says(`Remove "one"?`, "go on over there")
		f.presses("Cancel")
		if len(f.saved()) != 1 {
			t.Fatal("removed without consent")
		}
		f.rightClick("host:" + f.id("one"))
		f.choose("Remove")
		f.presses("Remove")
		f.pass(2 * time.Second)
		if len(f.saved()) != 0 || f.model.machine.now.ID != machines.Own || f.surface("host:") {
			t.Error("it is still there")
		}
		if got := f.got("one"); slices.ContainsFunc(got, func(r string) bool { return strings.Contains(r, "close") || strings.Contains(r, "stop") }) {
			t.Errorf("the machine was asked for %q", got)
		}
	})
}

func TestNewSpaceAsksForTheMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one", "two")
		f.lose("two", errors.New("no route"))
		f.servers[""].SetDirs(folders("/here", "/", "alpha"))
		f.servers["one"].SetDirs(folders("/there", "/", "beta"))
		f.quiet()
		f.send(keys("ctrl+b", "shift+n")...)
		f.settle()
		f.sees("alpha", true)
		f.on("pickmachine")
		if got := f.labels(); !slices.Equal(got, []string{"this machine", "one"}) {
			t.Errorf("a space can go to %q", got)
		}
		f.choose("one")
		f.sees("beta", true)
		f.sees("alpha", false)
		f.snapshot("picker_machine")
		f.send(keys("tab")...)
		f.settle()
		f.sees("alpha", true)
		f.send(keys("tab")...)
		f.settle()
		f.quiet()
		f.send(keys("enter")...)
		f.settle()
		if f.model.machine.now.Target != "one" {
			t.Error("it did not switch")
		}
		f.wants("one", created("there", "/there"))
		f.wants("")
	})
}
