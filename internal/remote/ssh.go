package remote

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	// maxControlPath leaves room in a Unix socket address (103 bytes on macOS)
	// for the suffix of 17 bytes that ssh adds while it creates the socket.
	maxControlPath = 103 - 17
	controlPersist = "ControlPersist=600"
	knownHosts     = "StrictHostKeyChecking=yes"
	neverAskpass   = "SSH_ASKPASS_REQUIRE=never"
	// hostKeyOnly ends a connection after the host key, before ssh asks for a password.
	hostKeyOnly = "PreferredAuthentications=none"
)

// SSH reaches one target through the installed ssh. Keys, agent and settings of
// the user's ssh apply.
type SSH struct {
	Target string
	// Config is the ssh configuration file to use instead of the usual ones, "" for those.
	Config string
	Layout store.Layout
	// Managed adds Crew's own options: compression, keepalives, a connection
	// timeout and a shared connection of its own. Without it, only what keeps
	// ssh from asking in the background and from accepting unknown host keys
	// is set.
	Managed bool
	// Apart uses no shared connection, for what would hold up everything else on it. Without a login that needs
	// no person it fails with ErrAuthRequired, also where the shared one is open.
	Apart bool
	// ReadOnly changes nothing on this machine, for looking at targets without Managed: ssh uses Crew's shared
	// connection if one is open and never starts one, learns no host keys, and ends with what it has started.
	ReadOnly bool
	// quiet is the file of quietConfig that ssh reads in place of Config.
	quiet   string
	Program string // "" for the ssh in PATH
	// Renewed, if set, hears from Connect what became of an older server on the target.
	Renewed func(session.Renewal)
	// Timeout replaces queryTimeout, connectTimeout and kexTimeout, for tests.
	Timeout time.Duration
}

// controlPath is the socket of Crew's shared connection to the target, "" where
// there can be none.
// shortcut: with a data directory this long every call logs in anew, use a
// runtime directory with a short path if that happens to people.
func (s SSH) controlPath() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	// Another ssh gets a connection of its own: an open one would go on with the old program.
	of := s.identity()
	if s.Program != "" {
		of = s.Target + "\x00" + s.Config + "\x00" + s.Program
	}
	sum := sha256.Sum256([]byte(of))
	path, err := filepath.Abs(filepath.Join(s.Layout.Run(), "cm-"+hex.EncodeToString(sum[:8])))
	if err != nil || len(path) > maxControlPath {
		return ""
	}
	return path
}

// identity tells apart what is reached: the same name can stand for another
// machine in another configuration file.
func (s SSH) identity() string {
	if s.Config == "" {
		return s.Target
	}
	return s.Target + "\x00" + s.Config
}

// sharing keeps Crew apart from the shared connections of the user: it uses its
// own or none, so that it never ends one of theirs.
func (s SSH) sharing() []string {
	path := s.controlPath()
	if path == "" || s.Apart {
		return []string{"-S", "none"}
	}
	// ssh expands % in the path.
	return []string{"-S", strings.ReplaceAll(path, "%", "%%"), "-o", "ControlMaster=auto", "-o", controlPersist}
}

// borrowed uses the shared connection that is open already, if any.
func (s SSH) borrowed() []string {
	path := s.controlPath()
	if path == "" {
		return []string{"-S", "none"}
	}
	return []string{"-S", strings.ReplaceAll(path, "%", "%%"), "-o", "ControlMaster=no"}
}

// arguments are those of ssh for command on the target. Only an interactive
// call may ask for a password, and no call accepts an unknown host key.
func (s SSH) arguments(interactive bool, command string) []string {
	var args []string
	if config := cmp.Or(s.quiet, s.Config); config != "" {
		args = []string{"-F", config}
	}
	if s.Managed {
		args = append(append(args, "-C"), s.sharing()...)
	} else if s.ReadOnly {
		args = append(args, s.borrowed()...)
	} else if s.Apart {
		args = append(args, s.sharing()...)
	}
	options := []string{knownHosts}
	if s.ReadOnly {
		options = append(options, "UpdateHostKeys=no")
	}
	switch {
	case !interactive:
		options = append(options, "BatchMode=yes", "NumberOfPasswordPrompts=0")
		if s.Managed {
			options = append(options, "ConnectTimeout=10", "ConnectionAttempts=1",
				"ServerAliveInterval=15", "ServerAliveCountMax=4")
		}
	case s.Managed:
		options = append(options, "BatchMode=no", "NumberOfPasswordPrompts=3")
	}
	for _, o := range options {
		args = append(args, "-o", o)
	}
	return append(args, "-T", "--", s.Target, command)
}

// program checks what ssh is run for and returns its name.
func (s SSH) program() (string, error) {
	if err := CheckTarget(s.Target); err != nil {
		return "", err
	}
	if s.Config != "" {
		if err := configReadable(s.Config); err != nil {
			return "", err
		}
	}
	if s.Managed {
		if err := s.Layout.Ensure(); err != nil {
			return "", err
		}
	}
	if s.Program != "" {
		if err := CheckProgram(s.Program); err != nil {
			return "", err
		}
	}
	return cmp.Or(s.Program, "ssh"), nil
}

// CopyCommand is the command people can copy to reach the target the way qcrew does.
func (s SSH) CopyCommand() string { return Command(s.Program, s.Config, s.Target) }

// Shares says whether a login also serves later calls, through Crew's shared connection.
func (s SSH) Shares() bool { return s.Managed && s.controlPath() != "" }

// Login is the command of Authenticate, for a terminal elsewhere on this machine, and what has to be added to its
// environment. With newHost ssh shows the fingerprint of an unknown host key there and asks about it, and nothing else
// where a login would not serve later calls.
func (s SSH) Login(newHost bool) (command, env []string, err error) {
	program, err := s.program()
	if err != nil {
		return nil, nil, err
	}
	args := s.arguments(true, "exit")
	if newHost {
		at := slices.Index(args, knownHosts)
		args[at] = "StrictHostKeyChecking=ask"
		if !s.Shares() {
			args = slices.Insert(args, at+1, "-o", hostKeyOnly)
		}
	}
	return append([]string{program}, args...), []string{neverAskpass}, nil
}

func (s SSH) command(ctx context.Context, interactive bool, remoteCommand string) (*exec.Cmd, error) {
	program, err := s.program()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, program, s.arguments(interactive, remoteCommand)...)
	cmd.Env = environ()
	cmd.WaitDelay = pipeGrace
	return cmd, nil
}

// environ is that of ssh, which is to ask in the terminal itself or not at all.
func environ() []string {
	return append(slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "SSH_ASKPASS=") || strings.HasPrefix(kv, "SSH_ASKPASS_REQUIRE=")
	}), neverAskpass)
}

// quote makes s one word for a POSIX shell.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
