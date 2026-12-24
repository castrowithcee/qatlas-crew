//go:build !windows

package cli

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-kit/ptytest"

	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// attached runs "terminal attach w1:p1" at a terminal of its own, after a shell
// noted its process id in a file.
func attached(t *testing.T, env ...string) (*ptytest.Terminal, func() int) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := shortDir(t)
	term, err := ptytest.Start(ptytest.Command{
		Path: "/bin/sh",
		Args: []string{"-c",
			`sh -c 'echo $$ > pid; exec "$0" test-terminal attach w1:p1' "$0"; echo "code $?"; read line`, exe},
		Env: append([]string{
			"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "SHELL=/bin/sh", "TERM=xterm-256color",
			store.EnvHome + "=" + os.Getenv(store.EnvHome),
		}, env...),
		Dir: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Close() })
	return term, func() int {
		b, err := os.ReadFile(dir + "/pid")
		if err != nil {
			t.Fatal(err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			t.Fatal(err)
		}
		return pid
	}
}

type end func(*testing.T, *ptytest.Terminal, int)

func signalled(s syscall.Signal) end {
	return func(t *testing.T, _ *ptytest.Terminal, pid int) {
		if err := syscall.Kill(pid, s); err != nil {
			t.Fatal(err)
		}
	}
}

func typed(keys string) end {
	return func(t *testing.T, term *ptytest.Terminal, _ int) {
		if _, err := term.Write([]byte(keys)); err != nil {
			t.Fatal(err)
		}
	}
}

// Whatever ends it, the terminal is as before.
func TestTerminalAttach(t *testing.T) {
	stop := func(t *testing.T, term *ptytest.Terminal, _ int) {
		qcrew(t, 0, "stop")
		if err := term.WaitForText(deadline, "code "); err != nil {
			t.Fatal(err)
		}
		l, err := store.Home()
		if err != nil {
			t.Fatal(err)
		}
		startSession(t, l, "default") // for the cleanup, which stops it
	}
	tests := map[string]struct {
		end  end
		says []string
	}{
		"detach":       {typed("\x02q"), []string{"keeps running", "code 0"}},
		"terminate":    {signalled(syscall.SIGTERM), []string{"keeps running", "code 0"}},
		"hang up":      {signalled(syscall.SIGHUP), []string{"keeps running", "code 0"}},
		"kill":         {signalled(syscall.SIGKILL), []string{"code 137"}},
		"program ends": {typed("\x04"), []string{"the pane has closed", "code 1"}},
		"server stops": {stop, []string{"code 1"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			term, pid := typingAttached(t)
			tt.end(t, term, pid)
			wantRestored(t, term, tt.says)
		})
	}
}

// typingAttached attaches to the pane of a new session and types a line there.
func typingAttached(t *testing.T) (*ptytest.Terminal, int) {
	t.Helper()
	_, ids, _ := startAnswering(t, "default")
	// Another space, so that the session outlives the program.
	ctl(t, "", 0, "space", "create", "--session", "default")
	term, pid := attached(t)
	if err := term.WaitForText(deadline, "echo ready"); err != nil {
		t.Fatalf("%v\n%q", err, term.Output())
	}
	if _, err := term.Write([]byte("hi\r")); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envSession, "default")
	ctl(t, "", 0, "pane", "wait", ids["pane"], "--text", "got: hi", "--timeout", "60s")
	return term, pid()
}

func wantRestored(t *testing.T, term *ptytest.Terminal, says []string) {
	t.Helper()
	restored := func() bool {
		_, after, _ := strings.Cut(term.Output(), "\x1b[?1049h")
		for _, off := range []string{"\x1b[?1049l", "\x1b[?1006l", "\x1b[?2004l", "\x1b[?25h"} {
			if !strings.Contains(after, off) {
				return false
			}
		}
		echo, err := term.Echo()
		return err == nil && echo
	}
	if !testutil.Wait(deadline, restored) {
		t.Errorf("the terminal is not restored:\n%q", term.Output())
	}
	for _, part := range says {
		if err := term.WaitForText(deadline, part); err != nil {
			t.Errorf("%q is missing: %v\n%q", part, err, term.Output())
		}
	}
}

func TestTerminalAttachInsideAPane(t *testing.T) {
	startAnswering(t, "default")
	term, _ := attached(t, envInPane+"=1")
	if err := term.WaitForText(deadline, "allow_nested"); err != nil {
		t.Fatalf("%v\n%q", err, term.Output())
	}
}
