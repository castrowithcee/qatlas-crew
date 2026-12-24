package remote

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	// maxControlPath leaves room in a Unix socket address (103 bytes on macOS)
	// for the suffix of 17 bytes that ssh adds while it creates the socket.
	maxControlPath = 103 - 17
	controlPersist = "ControlPersist=600"
)

// SSH reaches one target through the installed ssh. Keys, agent and settings of
// the user's ssh apply.
type SSH struct {
	Target string
	Layout store.Layout
	// Managed adds Crew's own options: compression, keepalives, a connection
	// timeout and a shared connection of its own. Without it, only what keeps
	// ssh from asking in the background and from accepting unknown host keys
	// is set.
	Managed bool
	Program string // "" for the ssh in PATH
}

// controlPath is the socket of Crew's shared connection to the target, "" where
// there can be none.
// shortcut: with a data directory this long every call logs in anew, use a
// runtime directory with a short path if that happens to people.
func (s SSH) controlPath() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	sum := sha256.Sum256([]byte(s.Target))
	path, err := filepath.Abs(filepath.Join(s.Layout.Run(), "cm-"+hex.EncodeToString(sum[:8])))
	if err != nil || len(path) > maxControlPath {
		return ""
	}
	return path
}

// sharing keeps Crew apart from the shared connections of the user: it uses its
// own or none, so that it never ends one of theirs.
func (s SSH) sharing() []string {
	path := s.controlPath()
	if path == "" {
		return []string{"-S", "none"}
	}
	// ssh expands % in the path.
	return []string{"-S", strings.ReplaceAll(path, "%", "%%"), "-o", "ControlMaster=auto", "-o", controlPersist}
}

// arguments are those of ssh for command on the target. Only an interactive
// call may ask for a password, and no call accepts an unknown host key.
func (s SSH) arguments(interactive bool, command string) []string {
	var args []string
	if s.Managed {
		args = append(append(args, "-C"), s.sharing()...)
	}
	options := []string{"StrictHostKeyChecking=yes"}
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

func (s SSH) command(ctx context.Context, interactive bool, remoteCommand string) (*exec.Cmd, error) {
	if err := CheckTarget(s.Target); err != nil {
		return nil, err
	}
	if s.Managed {
		if err := s.Layout.Ensure(); err != nil {
			return nil, err
		}
	}
	program := s.Program
	if program == "" {
		program = "ssh"
	}
	cmd := exec.CommandContext(ctx, program, s.arguments(interactive, remoteCommand)...)
	// ssh is to ask in the terminal itself or not at all.
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "SSH_ASKPASS=") || strings.HasPrefix(kv, "SSH_ASKPASS_REQUIRE=")
	}), "SSH_ASKPASS_REQUIRE=never")
	cmd.WaitDelay = pipeGrace
	return cmd, nil
}

// quote makes s one word for a POSIX shell.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// shell runs script on the target with /bin/sh, whatever the login shell is,
// and also finds programs where the installer of qcrew puts them.
func shell(script string) string {
	return "/bin/sh -c " + quote(`PATH="$PATH:$HOME/.local/bin"; export PATH; `+script)
}
