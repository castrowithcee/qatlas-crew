// The commands for saved machines follow herdr (src/cli/machine.rs,
// Apache-2.0), see THIRD_PARTY_NOTICES.md.

package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const machineUsage = `usage:
  qcrew machine list [--json]                list the saved machines
  qcrew machine status [MACHINE] [--json]    check them without asking for anything
  qcrew machine reconnect MACHINE            log in here in the terminal and check the machine
  qcrew machine add TARGET [--name NAME] [--session NAME] [--ssh-config PATH]
                                             start qcrew on an SSH target and save it
  qcrew machine rename MACHINE --name NAME   give a machine another name
  qcrew machine remove MACHINE               forget a machine
  qcrew machine enable MACHINE               switch a machine on
  qcrew machine disable MACHINE              switch a machine off
  qcrew COMMAND --machine MACHINE            run a command that controls a session there

MACHINE is the name or the ID of a saved machine. TARGET is what ssh takes: host, user@host or
ssh://user@host:port. With --ssh-config, ssh reads that file instead of its usual ones for this
machine, every time. Removing or disabling a machine leaves its sessions running. Only add and
reconnect ask for anything, and only in a terminal: for a password, and before they install or update
qcrew there.
`

// errUsage asks for the usage text and exit code 2.
var errUsage = errors.New("usage")

// machines is one run of "qcrew machine".
type machines struct {
	layout         store.Layout
	terminal       *os.File // to log in with, nil without one
	stdin          io.Reader
	stdout, stderr io.Writer
}

// machineFlags are the flags of all commands, each takes only its own.
type machineFlags struct {
	json          bool
	name, session string
	sshConfig     string
}

type machineCommand struct {
	flags    []string
	min, max int // of the arguments
	run      func(m *machines, args []string, f machineFlags) error
}

var machineCommands = map[string]machineCommand{
	"list":      {[]string{"json"}, 0, 0, (*machines).list},
	"status":    {[]string{"json"}, 0, 1, (*machines).status},
	"reconnect": {nil, 1, 1, (*machines).reconnect},
	"add":       {[]string{"name", "session", "ssh-config"}, 1, 1, (*machines).add},
	"rename":    {[]string{"name"}, 1, 1, (*machines).rename},
	"remove":    {nil, 1, 1, (*machines).remove},
	"enable":    {nil, 1, 1, enabling(true)},
	"disable":   {nil, 1, 1, enabling(false)},
}

// RunMachine runs "qcrew machine <args>" and returns the exit code.
func RunMachine(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		fmt.Fprint(stdout, machineUsage)
		return 0
	}
	m := &machines{stdin: stdin, stdout: stdout, stderr: stderr}
	if in, out := terminalOf(stdin), terminalOf(stderr); in != nil && out != nil {
		m.terminal = in
	}
	err := m.run(args)
	var status exitStatus
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage):
		fmt.Fprint(stderr, machineUsage)
		return 2
	case errors.As(err, &status):
		return int(status)
	}
	return fail(stderr, err)
}

func terminalOf(stream any) *os.File {
	if f, ok := stream.(*os.File); ok && term.IsTerminal(f.Fd()) {
		return f
	}
	return nil
}

func (m *machines) run(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	cmd, ok := machineCommands[args[0]]
	if !ok {
		return errUsage
	}
	words, f, err := parseMachineFlags(cmd.flags, args[1:])
	if err != nil || len(words) < cmd.min || len(words) > cmd.max {
		return errUsage
	}
	if m.layout, err = store.Home(); err != nil {
		return err
	}
	return cmd.run(m, words, f)
}

// parseMachineFlags accepts the flags named in own before and after the
// arguments, each once.
func parseMachineFlags(own, args []string) (words []string, f machineFlags, err error) {
	set := flag.NewFlagSet("machine", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	seen := map[string]bool{}
	for _, name := range own {
		to := map[string]*string{"name": &f.name, "session": &f.session, "ssh-config": &f.sshConfig}[name]
		if to == nil {
			set.BoolVar(&f.json, name, false, "")
			continue
		}
		set.Func(name, "", func(v string) error {
			if seen[name] || v == "" {
				return errUsage
			}
			seen[name], *to = true, v
			return nil
		})
	}
	for {
		if err := set.Parse(args); err != nil {
			return nil, f, err
		}
		if args = set.Args(); len(args) == 0 {
			return words, f, nil
		}
		words, args = append(words, args[0]), args[1:]
	}
}

func (m *machines) offer(s remote.SSH) offer {
	return offer{ssh: s, terminal: m.terminal, out: m.stderr}
}

// ssh is how this machine reaches target, as its settings say.
func (m *machines) ssh(target, sshConfig string) remote.SSH {
	return sshTo(m.layout, target, sshConfig)
}

// targetTimeout is replaced in tests, see remote.SSH.
var targetTimeout time.Duration

func sshTo(l store.Layout, target, sshConfig string) remote.SSH {
	cfg := sshSettings(l)
	return remote.SSH{Target: target, Config: sshConfig, Layout: l, Managed: cfg.SSHOptions, Program: cfg.SSHProgram,
		Timeout: targetTimeout}
}

func sshSettings(l store.Layout) config.Config {
	if settings, _, err := config.Open(l.ConfigFile()); err == nil {
		return settings.Config()
	}
	return config.Default()
}

func (m *machines) json(v any) error {
	enc := json.NewEncoder(m.stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func (m *machines) list(_ []string, f machineFlags) error {
	all, err := remote.Machines(m.layout)
	if err != nil {
		return err
	}
	if f.json {
		return m.json(append([]remote.Machine{}, all...)) // [] without any
	}
	if len(all) == 0 {
		fmt.Fprintln(m.stdout, "No saved machines.")
		return nil
	}
	w := tabwriter.NewWriter(m.stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tTARGET\tSESSION\tSTATE\tID")
	for _, one := range all {
		state := "enabled"
		if !one.Enabled {
			state = "disabled"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", one.Name, one.Target, one.Session, state, one.ID)
	}
	return w.Flush()
}

func (m *machines) rename(args []string, f machineFlags) error {
	if f.name == "" {
		return errUsage
	}
	one, err := remote.Rename(m.layout, args[0], f.name)
	if err == nil {
		fmt.Fprintf(m.stdout, "Renamed machine %q to %q.\n", args[0], one.Name)
	}
	return err
}

func (m *machines) remove(args []string, _ machineFlags) error {
	one, err := remote.Remove(m.layout, args[0])
	if err == nil {
		fmt.Fprintf(m.stdout, "Removed machine %q. Its sessions keep running.\n", one.Name)
	}
	return err
}

func enabling(on bool) func(*machines, []string, machineFlags) error {
	done := "Disabled"
	if on {
		done = "Enabled"
	}
	return func(m *machines, args []string, _ machineFlags) error {
		one, err := remote.SetEnabled(m.layout, args[0], on)
		if err == nil {
			fmt.Fprintf(m.stdout, "%s machine %q.\n", done, one.Name)
		}
		return err
	}
}
