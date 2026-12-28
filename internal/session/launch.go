package session

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// ServerCommand is the first argument of the program when it is to run the
// server of a session. The second one is the name of the session.
const ServerCommand = "server"

// launchCommand is a server process to start in the background.
type launchCommand struct {
	exe  string
	args []string
	dir  string
	env  []string
	log  *os.File // gets what the server writes to its standard streams
}

// process is a launched server.
type process struct {
	pid   int
	kill  func()
	ended chan struct{}
	ok    bool // ended with status 0, valid once ended is closed
	// release frees what watches the server. nil if there is nothing to free.
	release func()
}

// letGo leaves the server, if there is one, to itself.
func (p *process) letGo() {
	if p != nil && p.release != nil {
		p.release()
	}
}

// command describes the server of the session, or with HolderCommand the
// process that holds its programs. The caller closes log.
func (s *Session) command(role string) (launchCommand, error) {
	exe, err := os.Executable()
	if err != nil {
		return launchCommand{}, fmt.Errorf("find the qcrew program: %w", err)
	}
	log, err := openLogFile(s.LogFile())
	if err != nil {
		return launchCommand{}, err
	}
	dir := s.workDir()
	env := withoutPaneTemp(os.Environ(), s.layout.Tmp())
	if os.Getenv(store.EnvHome) != "" {
		env = setEnv(env, store.EnvHome, s.layout.Root) // may be relative to another directory
	}
	if runtime.GOOS != "windows" {
		env = setEnv(env, "PWD", dir)
	}
	return launchCommand{exe: exe, args: []string{role, s.name}, dir: dir, env: env, log: log}, nil
}

// workDir is the directory of the server and of panes that name none. It is
// not the caller's, which could then no longer be unmounted or, on Windows,
// removed.
func (s *Session) workDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		if st, err := os.Stat(home); err == nil && st.IsDir() {
			return home
		}
	}
	return s.layout.Root
}

func setEnv(env []string, key, value string) []string {
	env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return k == key || runtime.GOOS == "windows" && strings.EqualFold(k, key)
	})
	return append(env, key+"="+value)
}

func (c launchCommand) cmd() *exec.Cmd {
	cmd := exec.Command(c.exe, c.args...)
	cmd.Dir, cmd.Env = c.dir, c.env
	cmd.Stdout, cmd.Stderr = c.log, c.log
	return cmd
}

// startProcess starts cmd and notices its end.
func startProcess(cmd *exec.Cmd) (*process, error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &process{pid: cmd.Process.Pid, kill: func() { _ = cmd.Process.Kill() }, ended: make(chan struct{})}
	go func() {
		p.ok = cmd.Wait() == nil
		close(p.ended)
	}()
	return p, nil
}
