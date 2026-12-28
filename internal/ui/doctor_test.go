package ui

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/doctor"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// setupHere imitates the setup of this machine. Nothing of the real one is looked at.
type setupHere struct {
	servers []doctor.Server
	broken  error // why a server cannot be replaced
	renewed []string
	during  func() // runs while the servers are asked
	ctx     context.Context
}

// withSetup gives the user interface a setup whose servers of these sessions are older than the program.
func withSetup(f *fixture, older ...string) *setupHere {
	s := &setupHere{}
	for _, name := range older {
		s.servers = append(s.servers, doctor.Server{Session: name, State: doctor.ServerRunning, Version: "v1.1.0"})
	}
	root := filepath.Join(f.t.TempDir(), "crew") // which is not there
	f.model.side.Doctor = func() (doctor.Deps, error) {
		return doctor.Deps{
			Layout: store.Layout{Root: root}, GOOS: "linux", Version: "v1.2.0", Environ: []string{"KITTY_WINDOW_ID=1"},
			Sessions: func(ctx context.Context) ([]doctor.Server, error) {
				if s.ctx = ctx; s.during != nil {
					s.during()
				}
				return slices.Clone(s.servers), nil
			},
			Renew: func(name string) error {
				if s.broken != nil {
					return s.broken
				}
				s.renewed = append(s.renewed, name)
				for i := range s.servers {
					if s.servers[i].Session == name {
						s.servers[i].Version = "v1.2.0"
					}
				}
				return nil
			},
			Tmux:      func(context.Context, ...string) (string, error) { return "", errors.New("no tmux") },
			FreeSpace: func(string) (uint64, error) { return 1 << 40, nil },
			Machines:  func() ([]remote.Machine, error) { return nil, nil },
			SSH:       func(remote.Machine) remote.SSH { return remote.SSH{} },
		}, nil
	}
	f.model.colors.profile = tui.ProfileTrueColor
	f.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty}, tea.KeyboardEnhancementsMsg{})
	return s
}

func (f *fixture) doctor() *doctorWindow {
	f.t.Helper()
	w, ok := f.model.pop.(*doctorWindow)
	if !ok {
		f.t.Fatalf("no doctor\n%s", f.screen())
	}
	return w
}

// reportShot is snapshot of a finished report. On Windows the rights are not checked, so the report is another one.
func (f *fixture) reportShot(name string) {
	f.t.Helper()
	if runtime.GOOS != "windows" {
		f.snapshot(name)
	}
}

// finds checks what the finished window says, and what it does not.
func (f *fixture) finds(want []string, not ...string) {
	f.t.Helper()
	text := f.doctor().plain()
	for _, w := range want {
		if !strings.Contains(text, w) {
			f.t.Errorf("no %q in\n%s", w, text)
		}
	}
	for _, n := range not {
		if strings.Contains(text, n) {
			f.t.Errorf("%q in\n%s", n, text)
		}
	}
}

func (f *fixture) offersFix(want bool) {
	f.t.Helper()
	if f.has("doctor:"+doctorFix) != want {
		f.t.Errorf("Fix is offered: %t\n%s", !want, f.screen())
	}
}

func TestDoctorWithNothingToRepair(t *testing.T) {
	f := start(t, wide, 40, panes)
	withSetup(f)
	f.on("menu")
	f.choose(doctorTitle)
	f.settle()
	f.finds([]string{"0 errors, 0 warnings, ", "ok: colors", "ok: clipboard", "ok: images", "ok: extended keys",
		"unknown: git\n  qcrew cannot search for it, PATH is empty\n  Run 'git --version'"}, doctorFix)
	f.offersFix(false)
	f.reportShot("doctor_nothing")
	f.press("enter")
	if f.model.pop != nil {
		t.Error("Close is not the chosen button")
	}
}

func TestDoctorKnowsTheTerminalOfTheClient(t *testing.T) {
	f := start(t, wide, 40, panes)
	s := withSetup(f)
	f.model.colors.profile, f.model.kbd.extended = tui.ProfileANSI256, false
	f.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks})
	f.model.showDoctor()
	f.send(wakeMsg{})
	f.finds([]string{"warning: colors", "info: images"})
	if s.ctx == nil {
		t.Error("nothing was checked")
	}
}

func TestDoctorRepairsAfterAClick(t *testing.T) {
	f := start(t, wide, 40, panes)
	s := withSetup(f, "api", "web")
	s.servers = append(s.servers, doctor.Server{Session: "lost", State: doctor.ServerInterrupted})
	f.actions("doctor")
	f.press("enter")
	f.finds([]string{"1 error, 2 warnings", "Fix does this:\n· Replace the older server of session api, its programs go on\n  qcrew session restart api\n",
		"error: session lost\n  its programs run without a server\n  Run 'qcrew session restart lost', which keeps the programs.\nwarning: session api"})
	f.offersFix(true)
	f.reportShot("doctor_findings")
	if n := f.everySurface("doctor"); n != 5 {
		t.Errorf("%d targets, want ×, the scroll bar, Copy report, Close and Fix", n)
	}
	if len(s.renewed) != 0 {
		t.Fatal("repaired without a click")
	}
	f.on("doctor:" + doctorFix)
	f.settle()
	if !slices.Equal(s.renewed, []string{"api", "web"}) {
		t.Errorf("repaired %q", s.renewed)
	}
	f.finds([]string{"Repaired: Replace the older server of session web", "1 error, 0 warnings", "ok: session api"}, "Fix does this")
	f.offersFix(false) // what is left the user has to do
}

func TestDoctorByKeysAlone(t *testing.T) {
	f := start(t, wide, 40, panes)
	s := withSetup(f, "api")
	f.model.showDoctor()
	f.send(wakeMsg{})
	f.press("tab", "tab", "enter") // Fix, then Copy report
	if len(f.copies) != 1 || f.copies[0] != f.doctor().plain() || len(s.renewed) != 0 {
		t.Fatalf("copied %q, repaired %q", f.copies, s.renewed)
	}
	f.press("shift+tab", "enter")
	if !slices.Equal(s.renewed, []string{"api"}) {
		t.Errorf("repaired %q", s.renewed)
	}
	f.press("esc")
	if f.model.pop != nil {
		t.Error("still open")
	}
}

func TestDoctorRepairFails(t *testing.T) {
	f := start(t, wide, 40, panes)
	s := withSetup(f, "api")
	s.broken = errors.New("the server did not \x1b[31mstart")
	f.model.showDoctor()
	f.send(wakeMsg{})
	f.on("doctor:" + doctorFix)
	f.settle()
	f.finds([]string{"Failed: Replace the older server of session api, its programs go on: the server did not [31mstart", "warning: session api"},
		"Repaired")
	f.offersFix(true)
}

func TestDoctorThatCannotCheck(t *testing.T) {
	f := start(t, wide, 40, panes)
	f.model.side.Doctor = func() (doctor.Deps, error) { return doctor.Deps{}, errors.New("no home folder") }
	f.model.showDoctor()
	f.send(wakeMsg{})
	f.finds([]string{"qcrew could not check the setup: no home folder"})
	f.offersFix(false)
}

// doctorSteps opens the window and returns its steps, which the test hands on itself, up to the check of the servers.
func doctorSteps(f *fixture) (pending tea.Cmd) {
	f.t.Helper()
	f.model.showDoctor()
	return takeSteps(f, "Checking servers of the sessions")
}

func takeSteps(f *fixture, until string) tea.Cmd {
	f.t.Helper()
	for range 50 {
		next := f.model.later[len(f.model.later)-1]
		f.model.later = nil
		if f.doctor().now.doing == until {
			return next
		}
		msg, ok := next().(doctorMsg)
		if !ok {
			break
		}
		msg.fire(f.model)
	}
	f.t.Fatalf("never at %q", until)
	return nil
}

func TestDoctorClosedDuringTheCheck(t *testing.T) {
	f := start(t, wide, 24, panes)
	s := withSetup(f, "api")
	asked, ended := make(chan struct{}), make(chan struct{})
	s.during = func() { close(asked); <-s.ctx.Done(); close(ended) }
	next := doctorSteps(f)
	<-asked
	f.snapshot("doctor_checking")
	f.offersFix(false)
	f.press("esc")
	<-ended
	if msg := next(); msg != nil || f.model.pop != nil {
		t.Errorf("still at it: %v", msg)
	}
	s.during = nil
	f.model.showDoctor()
	f.send(wakeMsg{})
	f.finds([]string{"warning: session api"})
}

func TestDoctorClosedDuringTheRepair(t *testing.T) {
	f := start(t, wide, 40, panes)
	s := withSetup(f, "api")
	f.model.showDoctor()
	f.send(wakeMsg{})
	w := f.doctor()
	w.press(f.model, doctorFix)
	next := takeSteps(f, "Replace the older server of session api, its programs go on")
	f.press("esc")
	if f.model.pop != nil {
		t.Fatal("still open")
	}
	f.model.showDoctor()
	if f.doctor() != w {
		t.Error("another check runs beside the repair")
	}
	f.run(next)
	if !slices.Equal(s.renewed, []string{"api"}) || f.model.repairing != nil {
		t.Errorf("repaired %q", s.renewed)
	}
	f.finds([]string{"Repaired: ", "ok: session api"})
}

func TestLeavingFinishesTheRepairs(t *testing.T) {
	f := start(t, wide, 40, panes)
	s := withSetup(f, "api", "web")
	f.model.showDoctor()
	f.send(wakeMsg{})
	f.doctor().press(f.model, doctorFix)
	takeSteps(f, "Replace the older server of session api, its programs go on")
	s.during = func() { <-s.ctx.Done() } // the check after the repairs has no end of its own
	var said strings.Builder
	f.model.finishRepairs(&said)
	if !slices.Equal(s.renewed, []string{"api", "web"}) || said.Len() == 0 || f.model.repairing != nil {
		t.Errorf("repaired %q, said %q", s.renewed, said.String())
	}
	f.model.finishRepairs(nil) // nothing is left
}

func TestDoctorInTheNarrowView(t *testing.T) {
	f := startNarrow(t, 40, 20, panes)
	withSetup(f, "api")
	f.line("do:doctor")
	f.reportShot("doctor_narrow")
	w := f.doctor()
	f.scrollsWindow(func() int { return w.first })
	f.on("doctor:" + doctorFix)
	f.settle()
	f.finds([]string{"ok: session api"})
}

func TestDoctorTextIsSelectable(t *testing.T) {
	f := start(t, wide, 40, panes)
	withSetup(f, "api")
	f.model.showDoctor()
	f.send(wakeMsg{})
	l, rows := f.doctor().layout(f.model)
	i := slices.IndexFunc(rows, func(r doctorRow) bool { return r.text == "qcrew session restart api" })
	y := l.content.Y + i
	f.drag(l.content.X+2, y, [2]int{l.content.X + 20, y}, [2]int{l.content.X + 60, y})
	f.wantCopies("qcrew session restart api")
}

// Each state has to be readable on a dark and a light ground, also where the text wraps.
func TestDoctorStates(t *testing.T) {
	for _, ground := range []string{"dark", "light"} {
		for name, width := range map[string]int{"40": 40, "72": 72, "wide": wide} {
			f := startWindows(t, width, ground)
			s := withSetup(f, "api")
			s.servers = append(s.servers, doctor.Server{Session: "lost", State: doctor.ServerInterrupted})
			// Without pictures the icons are symbols, and the images are the finding for information.
			f.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks}, tea.WindowSizeMsg{Width: width, Height: 56})
			f.model.showDoctor()
			f.send(wakeMsg{})
			f.reportShot("doctor_states_" + name + "_" + ground)
		}
	}
}
