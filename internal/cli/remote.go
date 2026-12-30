// The options of --remote follow herdr (src/remote/args.rs, Apache-2.0), see
// THIRD_PARTY_NOTICES.md.

package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

const remoteUsage = `usage:
  qcrew --remote TARGET [--session NAME] [--remote-keybindings local|server] [--ssh-config PATH]

Open a session on another machine, which is not saved. TARGET is what ssh takes: host, user@host
or ssh://user@host:port. NAME is "default" if omitted. With --ssh-config, ssh reads that file
instead of its usual ones. With "server", the keys and commands of the settings of the target apply
instead of those here.
`

// far is a session on another machine that this client shows.
type far struct {
	ssh        remote.SSH
	session    string
	serverKeys bool
}

// parseRemote reads the arguments of "qcrew --remote".
func parseRemote(args []string) (target, sshConfig, sessionName, keys string, err error) {
	values := map[string]string{}
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(args[i], "=")
		switch name {
		case "--remote", "--session", "--remote-keybindings", "--ssh-config":
		default:
			return "", "", "", "", fmt.Errorf("unknown argument %q", visible(args[i], ""))
		}
		if !joined {
			if i++; i < len(args) {
				value = args[i]
			}
		}
		if _, twice := values[name]; twice {
			return "", "", "", "", fmt.Errorf("%s can only be given once", name)
		}
		if value == "" {
			return "", "", "", "", fmt.Errorf("missing value for %s", name)
		}
		values[name] = value
	}
	target, sessionName, keys = values["--remote"], values["--session"], values["--remote-keybindings"]
	switch {
	case target == "":
		err = errors.New("--session, --remote-keybindings and --ssh-config need --remote")
	case keys != "" && keys != "local" && keys != "server":
		err = errors.New("--remote-keybindings must be 'local' or 'server'")
	default:
		if err = remote.CheckTarget(target); err == nil {
			sshConfig, err = remote.OwnSSHConfig(values["--ssh-config"])
		}
	}
	if sessionName == "" {
		sessionName = session.Default
	}
	return target, sshConfig, sessionName, keys, err
}

// RunRemote runs "qcrew --remote TARGET" and returns the exit code.
func RunRemote(args []string, stdout, stderr io.Writer) int {
	target, sshConfig, name, keys, err := parseRemote(args)
	if err != nil {
		fmt.Fprintf(stderr, "qcrew: %v\n%s", err, remoteUsage)
		return 2
	}
	layout, err := store.Home()
	if err != nil {
		return fail(stderr, err)
	}
	// Of the session here only the settings file is used.
	local, err := session.Open(layout, session.Default)
	if err == nil {
		_, err = session.Open(layout, name) // checks the name
	}
	if err == nil {
		f := &far{ssh: sshTo(layout, target, sshConfig), session: name, serverKeys: keys == "server"}
		err = refuseNested(local) // before anything is offered
		note := ""
		if err == nil {
			// Before the offer, so that the other machine is compared with the new version.
			var done bool
			if done, note, err = updateAtStart(local, f.arguments(), stdout); done {
				return exitCode(err, stderr)
			}
		}
		if in := terminalOf(os.Stdin); err == nil && in != nil && terminalOf(stdout) != nil {
			err = offer{ssh: f.ssh, terminal: in, out: stdout}.run(context.Background())
		}
		if err == nil {
			err = attachTo(local, f, note, stdout)
		}
	}
	return exitCode(err, stderr)
}

// exitCode is that of a session on another machine that has ended with err.
func exitCode(err error, stderr io.Writer) int {
	var status exitStatus
	if errors.As(err, &status) {
		return int(status)
	}
	if err != nil {
		return fail(stderr, err)
	}
	return 0
}

// arguments are those that open f again.
func (f *far) arguments() []string {
	args := []string{"--remote", f.ssh.Target, "--session", f.session}
	if f.serverKeys {
		args = append(args, "--remote-keybindings", "server")
	}
	if f.ssh.Config != "" {
		args = append(args, "--ssh-config", f.ssh.Config)
	}
	return args
}

// file names what this machine keeps about f. A hash, as a target can hold
// anything.
func (f *far) file() string {
	of := f.ssh.Target + "\x00" + f.session
	if f.ssh.Config != "" {
		of += "\x00" + f.ssh.Config
	}
	sum := sha256.Sum256([]byte(of))
	return filepath.Join(f.ssh.Layout.State(), "remote", hex.EncodeToString(sum[:16]))
}

// sidebar loads how this machine showed f the last time.
func (f *far) sidebar() (*ui.Sidebar, error) {
	if err := os.MkdirAll(filepath.Dir(f.file()), 0o700); err != nil {
		return &ui.Sidebar{}, err
	}
	return ui.LoadSidebar(f.file() + ".json")
}

// adjust changes what side assumes about a server on this machine.
func (f *far) adjust(side *ui.Sidebar, stdout io.Writer) error {
	side.Host = remote.Host(f.ssh.Target)
	side.Prompts.Dir = f.file() + "-prompts"
	if !f.serverKeys {
		return nil
	}
	ctx := context.Background()
	var data []byte
	err := reach(ctx, f.ssh, os.Stdin, stdout, func() (err error) {
		data, err = f.ssh.Settings(ctx)
		return err
	})
	if err != nil {
		return err
	}
	cfg := config.Default()
	if len(data) > 0 {
		var problems []config.Problem
		cfg, problems = config.Parse("config.yaml on "+f.ssh.Target, data)
		for _, p := range problems[:min(len(problems), 5)] {
			fmt.Fprintln(stdout, visible(p.Error(), ""))
		}
	}
	side.Prompts.Key = func() string { return cfg.PromptKey }
	side.Prompts.Keys = cfg.Keymap
	side.Prompts.FromServer = true
	side.ImagePasteKey = func() string { return cfg.ImagePasteKey }
	return nil
}

// dialing is how to reach f now: a change of the chosen ssh holds for the next connection.
func (f *far) dialing() remote.SSH {
	ssh := f.ssh
	ssh.Program = sshSettings(ssh.Layout).SSHProgram
	return ssh
}

// connect logs in if needed and reaches the server of the session.
func (f *far) connect(stdout io.Writer) (*proto.Conn, error) {
	ctx, ssh := context.Background(), f.dialing()
	var conn *proto.Conn
	err := reach(ctx, ssh, os.Stdin, stdout, func() (err error) {
		conn, err = ssh.Connect(ctx, f.session, clientCapabilities...)
		return err
	})
	return conn, err
}

// telling is ssh for a machine without a saved name that tells the user interface about older servers there.
func telling(ssh remote.SSH, renewals *ui.Renewals) remote.SSH {
	ssh.Renewed = func(r session.Renewal) { renewals.Add(remote.Host(ssh.Target), r) }
	return ssh
}

// farewell says why the session is no longer on the screen.
func (f *far) farewell(err error, stdout io.Writer) error {
	at := fmt.Sprintf("session %q on %s", f.session, f.ssh.Target)
	switch {
	case err == nil:
		fmt.Fprintf(stdout, "Detached. The %s keeps running.\n", at)
	case errors.Is(err, ui.ErrNoSpace):
		fmt.Fprintf(stdout, "The last space of %s was closed.\n", at)
	case !errors.Is(err, client.ErrClosed):
		return err
	default:
		return fmt.Errorf("the connection to the %s has ended: %w\nOpen it again with: %s",
			at, err, reopen(f.ssh.Target, f.ssh.Config, f.session))
	}
	return nil
}
