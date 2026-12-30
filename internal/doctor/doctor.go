// Package doctor checks the setup of qcrew and repairs what it safely can, on the registry, findings and repairs
// of the kit. It draws nothing: the command and the user interface build the same registry with New.
//
// A check changes nothing and starts no server. All of them together end within 30 seconds, and what cannot be
// determined is unchecked, not an error. No text quotes files, tools or other machines beyond versions and paths.
package doctor

import (
	"context"
	"errors"
	"os"
	"runtime"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// The areas of the checks.
const (
	AreaVersion  = "version"
	AreaSettings = "settings"
	AreaTerminal = "terminal"
	AreaTools    = "tools"
	AreaMachines = "machines"
)

// The default time limits of the parts that can hang. With the limits of the other checks they stay below 30 seconds.
const (
	sessionTimeout  = 6 * time.Second
	terminalTimeout = 2 * time.Second
	tmuxTimeout     = 500 * time.Millisecond
	leftoverTimeout = 2 * time.Second
	tempTimeout     = 2 * time.Second
	machineTimeout  = 12 * time.Second
	sentinelTimeout = 3 * time.Second
	// grace is what the kit allows beyond the own limit of a check, to end its processes.
	grace = 2 * time.Second
	// quickTimeout bounds a check that only reads local files.
	quickTimeout = 500 * time.Millisecond
	// maxText bounds a name or a path in a finding.
	maxText = 300
)

// Deps is what the checks look at. Local fills it for this machine.
type Deps struct {
	Layout  store.Layout
	GOOS    string
	Environ []string // never part of a report
	Version string   // of this program
	// NamedOnly reports a --confirm that names no finding. Nil means no.
	NamedOnly func() bool
	// Program is the path of this program, "" if unknown.
	Program string
	// SSHProgram is the ssh the settings choose, "" for the one in PATH.
	SSHProgram string

	// Sessions returns the sessions of this machine that have a server or programs, and starts nothing.
	Sessions func(context.Context) ([]Server, error)
	// Leftovers asks the server of a session for what its terminals left behind. Nil skips the check.
	Leftovers func(ctx context.Context, name string) ([]api.Leftover, error)
	// Renew replaces an older server of the session by one of this program, its programs go on.
	Renew func(name string) error
	// Terminal tells what the terminal can do. Nil means there is none.
	Terminal func(context.Context) (TerminalFacts, error)
	// Tmux asks the tmux that Environ names.
	Tmux func(ctx context.Context, args ...string) (string, error)
	// FreeSpace returns the bytes this user can still write below the folder.
	FreeSpace func(folder string) (uint64, error)
	// Machines returns the saved machines and changes nothing.
	Machines func() ([]remote.Machine, error)
	// SSH reaches a saved machine without asking for anything.
	SSH func(remote.Machine) remote.SSH

	// Started is told before each check that runs, step of all of them from 0. Nil is nobody.
	Started func(title string, step, all int)

	// SessionTimeout and MachineTimeout replace the default limits, zero keeps them.
	SessionTimeout, MachineTimeout time.Duration
}

// Local returns the Deps of this machine and process. Terminal stays nil: whoever has a terminal sets it, with
// ProbeTerminal or with what it already knows.
func Local() (Deps, error) {
	layout, err := store.Home()
	if err != nil {
		return Deps{}, err
	}
	program, err := os.Executable()
	if err != nil {
		program = ""
	}
	chosen := ""
	if settings, _, err := config.Open(layout.ConfigFile()); err == nil {
		chosen = settings.Config().SSHProgram
	}
	d := Deps{
		Layout: layout, GOOS: runtime.GOOS, Environ: os.Environ(), Version: buildinfo.Version, Program: program,
		FreeSpace:  freeSpace,
		Machines:   func() ([]remote.Machine, error) { return remote.Saved(layout) },
		SSHProgram: chosen,
		SSH: func(m remote.Machine) remote.SSH {
			return remote.SSH{Target: m.Target, Config: m.SSHConfig, Layout: layout, ReadOnly: true, Program: chosen}
		},
	}
	d.Sessions = func(ctx context.Context) ([]Server, error) { return localSessions(ctx, layout) }
	d.Leftovers = func(ctx context.Context, name string) ([]api.Leftover, error) {
		return askLeftovers(ctx, layout, name)
	}
	d.Renew = func(name string) error { return renew(layout, name) }
	d.Tmux = tmux(d.Environ)
	return d, nil
}

// New builds the registry of all checks. Its repairs only run when the caller has a yes.
func New(d Deps) (*kit.Registry, error) {
	if d.GOOS == "" || d.Sessions == nil || d.Renew == nil || d.Tmux == nil || d.FreeSpace == nil ||
		d.Machines == nil || d.SSH == nil {
		return nil, errors.New("doctor: incomplete dependencies, start from Local")
	}
	if d.SessionTimeout == 0 {
		d.SessionTimeout = sessionTimeout
	}
	if d.MachineTimeout == 0 {
		d.MachineTimeout = machineTimeout
	}
	r := kit.New(kit.Options{})
	var errs []error
	all := d.checks()
	for i, c := range all {
		if run := c.Run; d.Started != nil {
			c.Run = func(ctx context.Context) ([]kit.Finding, error) {
				d.Started(c.Title, i, len(all))
				return run(ctx)
			}
		}
		errs = append(errs, r.Register(c))
	}
	return r, errors.Join(errs...)
}

func (d Deps) checks() []kit.Check {
	quick := func(id, title, area string, run func() []kit.Finding) kit.Check {
		return kit.Check{ID: id, Title: title, Area: area, Timeout: quickTimeout,
			Run: func(context.Context) ([]kit.Finding, error) { return run(), nil }}
	}
	terminal := d.terminalChecks()
	machines := kit.Check{ID: "machines", Title: "other machines", Area: AreaMachines,
		Timeout: d.MachineTimeout + grace, Run: d.checkMachines}
	all := append(append([]kit.Check{
		quick("programs", "qcrew in PATH", AreaVersion, d.checkPrograms),
		{ID: "server", Title: "servers of the sessions", Area: AreaVersion, Timeout: d.SessionTimeout + grace,
			Run: d.checkServers},
		quick("config", "config.yaml", AreaSettings, d.checkConfig),
		quick("rights", "rights in the data folder", AreaSettings, d.checkRights),
		quick("space", "free space", AreaSettings, d.checkSpace),
		{ID: "temp", Title: "temporary files of terminals", Area: AreaSettings, Timeout: tempTimeout + grace,
			Run: d.checkTemp},
	}, terminal...),
		quick("git", "git", AreaTools, d.checkTool("git", "git --version", "Install git and make sure it is in PATH.")),
		quick("ssh", "ssh", AreaTools, d.checkSSH),
		kit.Check{ID: "integrations", Title: "integrations", Area: AreaTools, Timeout: 2 * time.Second,
			Run: func(context.Context) ([]kit.Finding, error) { return d.checkIntegrations(), nil }},
		kit.Check{ID: "sentinel", Title: "Sentinel", Area: AreaTools, Timeout: sentinelTimeout,
			Run: func(ctx context.Context) ([]kit.Finding, error) { return d.checkSentinel(ctx), nil }},
		machines,
	)
	if d.Leftovers != nil {
		all = append(all, kit.Check{ID: "leftovers", Title: "leftover processes", Area: AreaTools,
			Timeout: leftoverTimeout + grace, Run: d.checkLeftovers})
	}
	return all
}

func ok(subject string) []kit.Finding {
	return []kit.Finding{{Severity: kit.SeverityOK, Subject: subject}}
}

// unchecked says why qcrew cannot tell, and in check how to find out and what is fine.
func unchecked(subject, reason, check string) []kit.Finding {
	return []kit.Finding{{Severity: kit.SeverityUnchecked, Subject: subject, Reason: reason, NextStep: check}}
}

func problem(severity kit.Severity, subject, cause, next string) []kit.Finding {
	return []kit.Finding{{Severity: severity, Subject: subject, Cause: cause, NextStep: next}}
}

// clean makes a name or path of a file or tool fit for a report.
func clean(s string) string { return notify.Clean(s, maxText) }
