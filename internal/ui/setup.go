package ui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// setUpLabel is the action that brings a fitting qcrew to a machine.
const setUpLabel = "Set up qcrew"

// SetupHost is another machine that is being set up, as remote.SSH reaches it.
// None of it asks for anything.
type SetupHost interface {
	Detect(ctx context.Context) (remote.Install, error)
	Deliver(ctx context.Context, in remote.Install, d *remote.Delivery, progress func(done, total int64)) error
	Sessions(ctx context.Context) ([]string, error)
	Restart(ctx context.Context, in remote.Install, sessionName string) error
	Connect(ctx context.Context, sessionName string, capabilities ...string) (*proto.Conn, error)
	Shares() bool
	Login(newHost bool) (command, env []string, err error)
	CopyCommand() string
}

// Setup is what the user interface needs to change the saved machines and to set
// them up. The client of the user's machine gives it, as with Updates.
type Setup struct {
	Layout store.Layout
	// Host reaches target, with its ssh configuration file or "", as the settings of this machine say.
	Host func(target, sshConfig string) SetupHost
	// SSHConfig is the file whose names can be picked, "" for none.
	SSHConfig string
	// Wanted is what belongs on a target that has in, nil if what is there fits.
	Wanted func(ctx context.Context, in remote.Install) (*remote.Delivery, error)
	// AutoUpdates says whether other machines are updated by themselves, nil for no.
	AutoUpdates func() bool
}

// setupState is what goes on about the saved machines beside the user interface.
type setupState struct {
	config    string // the other ssh config file whose names are picked, "" for the usual one
	configDir string // the folder of the file chosen last
	job       *job
	logins    []login
	asked     map[string]bool // machines whose next state the user waits for, true once they were listed
	copied    copiedPath
}

// job is work on another machine whose dialog is open. It ends with the dialog.
type job struct {
	dialog *dialog
	stop   func()
}

// work runs fn beside the user interface and shows text meanwhile, which say
// replaces. What fn returns goes on with its result, unless the user has closed
// the dialog.
func (m *Model) work(title, text string, under overlay, fn func(ctx context.Context, say func(string)) func(*Model)) {
	d := &dialog{title: title, lines: []string{clean(text, false)}, buttons: []string{"Cancel"},
		picks: []func(*Model){nil}, under: under}
	if j := m.machine.setup.job; j != nil {
		j.stop()
	}
	stop := m.machine.all.Work(func(ctx context.Context, tell func(func())) {
		next := fn(ctx, func(text string) {
			tell(func() {
				d.lines = []string{clean(text, false)}
				m.relayout()
			})
		})
		tell(func() {
			if m.pop == overlay(d) {
				d.close(m)
				next(m)
			}
		})
	})
	m.machine.setup.job = &job{d, stop}
	m.show(d)
}

// setupRun sets up one target: that of a machine to be added, or of a saved one
// whose qcrew does not fit. Whatever happens to the saved machine meanwhile, all
// of it is about this target.
type setupRun struct {
	host    SetupHost
	target  string
	config  string  // the ssh config file of its own, "" for none
	id      string  // of the saved machine, "" for one to be added
	name    string  // of the machine, "" for its default
	session string  // to save, "" until it is known
	under   overlay // the settings, if it was started there
	tried   bool    // the user has tried to sign in
	renew   bool    // only the server is older if there is nothing to install
	note    string  // what there is to say at the end
}

func (r *setupRun) named() string {
	return cmp.Or(r.name, remote.DefaultName(r.target, r.sessionName()))
}

func (r *setupRun) sessionName() string { return cmp.Or(r.session, session.Default) }

func (r *setupRun) title() string {
	if r.id == "" {
		return "Add machine"
	}
	return "qcrew on " + clean(r.name, false)
}

// repairMachine sets up a saved machine whose qcrew does not fit.
func (m *Model) repairMachine(id string, under overlay) { m.setUp(id, under, false) }

// updateMachine brings a saved machine with an older server up to date. If the program installed there is new
// enough already, connecting anew replaces the server.
func (m *Model) updateMachine(id string) { m.setUp(id, nil, true) }

func (m *Model) setUp(id string, under overlay, renew bool) {
	if v, ok := m.viewOf(id); ok && m.side.Setup != nil {
		r := &setupRun{host: m.side.Setup.Host(v.Target, v.SSHConfig), target: v.Target, config: v.SSHConfig, id: id,
			name: v.Name, session: v.Session, under: under, renew: renew}
		r.begin(m)
	}
}

// moved reports that a saved machine is gone or stands for another target now.
func moved(id, target, sshConfig string) func(*Model) bool {
	return func(m *Model) bool {
		v, ok := m.viewOf(id)
		return !ok || v.Target != target || v.SSHConfig != sshConfig
	}
}

func (r *setupRun) lost() func(*Model) bool {
	if r.id == "" {
		return nil
	}
	return moved(r.id, r.target, r.config)
}

// begin finds out what is on the target. It changes nothing.
func (r *setupRun) begin(m *Model) {
	s := m.side.Setup
	if gone := r.lost(); gone != nil && gone(m) {
		return
	}
	r.note = ""
	m.work(r.title(), "Connecting to "+r.target+"...", r.under, func(ctx context.Context, _ func(string)) func(*Model) {
		if err := r.fits(s.Layout); err != nil {
			return func(m *Model) { r.refused(m, err, r.begin) }
		}
		in, err := r.host.Detect(ctx)
		if err != nil {
			return func(m *Model) { r.undetected(m, err) }
		}
		d, err := s.Wanted(ctx, in)
		return func(m *Model) { r.found(m, in, d, err) }
	})
}

// fits says why the machine cannot be added, nil for a saved one.
func (r *setupRun) fits(l store.Layout) error {
	if r.id != "" {
		return nil
	}
	return remote.CanAdd(l, r.named(), r.target, r.sessionName(), r.config)
}

// refused goes on after the directory of machines did not take one.
func (r *setupRun) refused(m *Model, err error, again func(*Model)) {
	if !errors.Is(err, remote.ErrNameTaken) {
		r.failed(m, err)
		return
	}
	field := newRenaming(clean(r.named(), false))
	m.show(&dialog{
		title: r.title(), lines: []string{clean(err.Error(), false) + ". Another name:"}, input: &field,
		buttons: []string{"Go on", "Cancel"}, under: r.under,
		accept: func(m *Model) {
			r.name = strings.TrimSpace(field.String())
			again(m)
		},
	})
}

func (r *setupRun) undetected(m *Model, err error) {
	unclear := errors.Is(err, remote.ErrNotInstalled) || errors.Is(err, remote.ErrFailed)
	switch {
	case needsPerson(err):
		r.signIn(m, err, r.begin)
	case unclear && r.id == "":
		r.join(m) // the connection says what is wrong
	default:
		r.failed(m, err)
	}
}

func (r *setupRun) signIn(m *Model, err error, again func(*Model)) {
	m.askLogin(loginAsk{name: r.named(), target: r.target, config: r.config, host: r.host, why: err, tried: r.tried, lost: r.lost(), under: r.under,
		next: func(m *Model) {
			if r.tried = true; m.pop == nil { // the settings have made room for the tab
				r.under = nil
			}
			again(m)
		}})
}

// found goes on with what the target has. err is why there is no program for it.
func (r *setupRun) found(m *Model, in remote.Install, d *remote.Delivery, err error) {
	switch {
	case err != nil && in.State == remote.Missing:
		r.failed(m, fmt.Errorf("qcrew is not installed on %s: %w", r.target, err))
		return
	case err != nil:
		r.note = "qcrew there was not checked for an update: " + err.Error()
	case d != nil && in.State == remote.Foreign:
		r.note = "qcrew at " + in.Path + " was not installed by qcrew or its installer. It is left as it is, update it the way " +
			"you installed it."
	case d != nil:
		r.askInstall(m, in, d)
		return
	}
	switch {
	case r.id == "":
		r.join(m)
	case r.note != "":
		r.failed(m, errors.New(r.note))
	case r.renew:
		if !r.lost()(m) {
			m.renewMachine(r.id)
		}
	default:
		r.askRestart(m, in, false)
	}
}

// askInstall is the question without which nothing changes on the target. Its
// default is no.
func (r *setupRun) askInstall(m *Model, in remote.Install, d *remote.Delivery) {
	verb, no := "Install", "Cancel"
	lines := []string{r.named() + " needs its own qcrew, so that spaces and agents go on there without this computer.",
		d.Way() + " Nothing else changes.",
		"For: " + in.System(), "Version: " + d.Label, "Target: " + r.target, "Place: " + in.Path}
	run := []func(*Model){func(m *Model) { r.install(m, in, d) }, nil}
	if in.State != remote.Missing {
		verb = "Update"
		lines[0] = "The qcrew on " + r.named() + " does not fit the one on this computer."
		lines[1] = d.Way() + " It takes the place of the one there."
		lines[3] += " instead of " + cmp.Or(in.Version, "an unknown one")
		if r.id == "" {
			no, run[1] = "Keep it", r.join
		}
	}
	for i, line := range lines {
		lines[i] = clean(line, false)
	}
	m.show(&dialog{title: verb + " qcrew on " + clean(r.named(), false) + "?", lines: lines, buttons: []string{verb, no}, at: 1,
		picks: run, lost: r.lost(), under: r.under})
}

func (r *setupRun) install(m *Model, in remote.Install, d *remote.Delivery) {
	m.work(r.title(), "Getting qcrew...", r.under, func(ctx context.Context, say func(string)) func(*Model) {
		with := *d
		with.Load = func(ctx context.Context, _ func(done, total int64)) ([]byte, map[string][]byte, error) {
			last := int64(-1)
			program, companions, err := d.Load(ctx, func(done, total int64) {
				if total > 0 && done*100/total != last {
					last = done * 100 / total
					say(fmt.Sprintf("Downloading qcrew (%s) for %s: %d%%", d.Label, in.System(), last))
				}
			})
			if err == nil {
				say("Putting qcrew for " + in.System() + " on " + r.target + " and checking it there...")
			}
			return program, companions, err
		}
		err := r.host.Deliver(ctx, in, &with, nil)
		return func(m *Model) {
			if err != nil {
				r.failed(m, err)
				return
			}
			r.askRestart(m, in, true)
		}
	})
}

// askRestart offers to replace the servers that still run the version before what
// is installed now. updated is false if nothing had to be installed.
func (r *setupRun) askRestart(m *Model, in remote.Install, updated bool) {
	why := "These sessions on " + r.target + " still run the version before: "
	nothing := "There is nothing to install: qcrew there (" + cmp.Or(in.Version, "unknown version") + ") is not older than this one."
	if !updated {
		why = nothing + " These sessions may still run an older version: "
	}
	m.work(r.title(), "Looking for running sessions...", r.under, func(ctx context.Context, _ func(string)) func(*Model) {
		names, err := r.host.Sessions(ctx)
		if err != nil {
			r.note = "Cannot see which sessions run there: " + err.Error()
			return r.ready
		}
		switch {
		case len(names) == 0 && updated:
			return r.ready
		case len(names) == 0:
			return func(m *Model) {
				if session.Older(m.runningVersion(), in.Version) {
					m.showGap(m.versionGap(r.id, "Using "+clean(r.name, false), in.Version))
					return
				}
				m.informOver(r.under, r.title(), nothing+" If it is newer, update qcrew on this machine.")
			}
		}
		return func(m *Model) {
			m.show(&dialog{title: "Restart qcrew on " + clean(r.named(), false) + "?", at: 1, buttons: []string{"Restart", "Not now"},
				lines: append(textLines(why+strings.Join(names, ", ")), "After a restart they have the installed version, and their programs go on."),
				picks: []func(*Model){func(m *Model) { r.restart(m, in, names) }, r.ready}, lost: r.lost(), under: r.under})
		}
	})
}

func (r *setupRun) restart(m *Model, in remote.Install, names []string) {
	m.work(r.title(), "Restarting...", r.under, func(ctx context.Context, say func(string)) func(*Model) {
		var problems []string
		for _, name := range names {
			say("Restarting session " + name + "...")
			if err := r.host.Restart(ctx, in, name); err != nil {
				problems = append(problems, fmt.Sprintf("Session %q was not restarted, its programs go on: %v", name, err))
			}
		}
		if len(problems) == 0 {
			return r.ready
		}
		return func(m *Model) {
			m.show(&dialog{title: r.title(), lines: textLines(problems...), buttons: []string{"Go on"},
				picks: []func(*Model){r.ready}, under: r.under})
		}
	})
}

// ready goes on once the target has what it needs.
func (r *setupRun) ready(m *Model) {
	if r.id == "" {
		r.join(m)
	} else if !r.lost()(m) {
		m.tryAgain(r.id)
	}
}

// join starts the server on the target, or finds it running, and saves the
// machine. The connection of the user interface follows by itself.
func (r *setupRun) join(m *Model) {
	s := m.side.Setup
	m.work(r.title(), "Starting qcrew on "+r.target+"...", r.under, func(ctx context.Context, _ func(string)) func(*Model) {
		failed := func(err error) func(*Model) {
			if needsPerson(err) {
				return func(m *Model) { r.signIn(m, err, r.join) }
			}
			return func(m *Model) { r.failed(m, err) }
		}
		if r.session == "" {
			names, err := r.host.Sessions(ctx)
			switch {
			case err != nil:
				return failed(err)
			case len(names) > 1:
				return func(m *Model) { r.askSession(m, names) }
			case len(names) == 1:
				r.session = names[0]
			}
		}
		if err := r.fits(s.Layout); err != nil {
			return func(m *Model) { r.refused(m, err, r.join) }
		}
		conn, err := r.host.Connect(ctx, r.sessionName())
		if err != nil {
			return failed(err)
		}
		_ = conn.Close()
		if ctx.Err() != nil {
			return failed(ctx.Err())
		}
		one, err := remote.Add(s.Layout, r.named(), r.target, r.sessionName(), r.config)
		if err != nil {
			return func(m *Model) { r.refused(m, err, r.join) }
		}
		return func(m *Model) { r.added(m, one) }
	})
}

func (r *setupRun) askSession(m *Model, names []string) {
	d := &dialog{title: "Which session?", lines: []string{"Several run on " + clean(r.target, false) + "."}, under: r.under}
	for _, name := range names {
		d.buttons = append(d.buttons, clean(name, false))
		d.tips = append(d.tips, "Join the session "+clean(name, false))
		d.picks = append(d.picks, func(m *Model) {
			r.session = name
			r.join(m)
		})
	}
	m.show(d)
}

func (r *setupRun) added(m *Model, one remote.Machine) {
	m.await(one.ID)
	m.hintSay(one.Name + " is added")
	if r.note != "" {
		m.informOver(r.under, one.Name+" is added", r.note)
	}
}

func (r *setupRun) failed(m *Model, err error) {
	title := r.title()
	if r.id == "" {
		title = clean(r.named(), false) + " was not added"
	}
	lines := textLines(err.Error())
	if r.note != "" && r.note != err.Error() {
		lines = append(lines, textLines(r.note)...)
	}
	m.show(&dialog{title: title, lines: lines, buttons: []string{"Try again", "Close"},
		picks: []func(*Model){r.begin, nil}, lost: r.lost(), under: r.under})
}

// textLines are the lines of texts that may come from another machine.
func textLines(texts ...string) []string {
	return strings.Split(strings.TrimSpace(clean(strings.Join(texts, "\n"), true)), "\n")
}

func (m *Model) informOver(under overlay, title string, texts ...string) {
	m.show(&dialog{title: clean(title, false), lines: textLines(texts...), under: under})
}

// changeMachines runs a change of the saved machines, which may have to wait for
// another process, and tells why it failed. The connections follow by themselves.
func (m *Model) changeMachines(what string, under overlay, change func(store.Layout) error) {
	l := m.side.Setup.Layout
	m.machine.all.Work(func(_ context.Context, tell func(func())) {
		if err := change(l); err != nil {
			tell(func() {
				if m.pop == under {
					m.informOver(under, what, err.Error())
				} else {
					m.hintRefused(what + ": " + err.Error())
				}
			})
		}
	})
}

// canSetUp reports that this client can set machines up.
func (m *Model) canSetUp() bool { return m.machine.all != nil && m.side.Setup != nil }

// ownView is this machine.
func (m *Model) ownView() *machineView {
	v, _ := m.viewOf(machines.Own)
	return v
}
