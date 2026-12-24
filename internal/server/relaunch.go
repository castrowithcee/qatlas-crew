package server

import (
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// After a restart of the machine a pane gets its shell. Only a full screen
// program that was in front runs again by itself. Any other command may be a
// script with effects, so it is typed but not sent off. In doubt nothing runs.

const (
	restartSetting = "restart_programs"

	// programSettle is how long a program must have the alternate screen to
	// itself: what another one printed there can arrive after its end.
	programSettle = 200 * time.Millisecond
	// maxTyped bounds a typed command. A terminal whose shell does not read yet
	// cuts longer lines, on macOS after 1024 bytes.
	maxTyped = 1000
)

// earlier is what is known of a pane from before this server.
type earlier struct {
	opened   []string // the command it was opened with
	replaced bool     // a shell already runs in place of that
	program  []string // the full screen program in front
	lostEnv  bool     // variables of the pane were not saved
	typing   typing
}

// typing is a command that goes to the shell of a restored pane.
type typing struct {
	command []string
	enter   bool // it also runs
}

// front is what a restart of the machine needs to know of the programs in a
// pane. It is guarded by pane.infoMu.
type front struct {
	shell bool // the pane's own program is a shell, not the command it was opened with
	// program is the full screen program last in front, nil for none, and end
	// when a look first missed it.
	program []string
	id      pty.ProcessID // zero if an earlier server has found it
	end     time.Time
	typed   bool // program only stands in the input, and nobody has touched that yet
}

func newFront(l launch) front {
	return front{shell: l.was.replaced || plainShell(l.command()), program: l.was.program}
}

// saveFirst saves the pane before its program starts. A restored one starts a
// shell in any case.
func (p *pane) saveFirst() {
	if p.launch.restored {
		p.infoMu.Lock()
		p.front.shell = true
		p.infoMu.Unlock()
	}
	if p.launch.ended == nil {
		p.s.saveNew(p.id)
	}
}

// restartsPrograms reads the setting. While it cannot be read nothing starts: it
// may be off.
func (s *Server) restartsPrograms() bool {
	if s.opts.ConfigFile == "" {
		return config.Default().RestartPrograms
	}
	f := config.ReadFile(s.opts.ConfigFile)
	return f.Config.RestartPrograms && !f.Unknown(restartSetting)
}

// savedLaunch is what a restored pane starts, unless the holder still has its
// program.
func (s *Server) savedLaunch(was state.SavedPane, restarts bool) launch {
	l := launch{
		Launch: api.Launch{Dir: was.Dir}, inheritedDir: true, resume: true, restored: true,
		scratch: s.scrollbackOf(was.Command),
		was:     earlier{opened: was.Command, replaced: was.Replaced, program: was.Program, lostEnv: was.Env},
	}
	if plainShell(was.Command) {
		l.Command = was.Command
	}
	switch {
	case l.scratch != "":
	case len(was.Program) > 0:
		l.was.typing = typing{command: was.Program, enter: restarts && !was.Env}
	case was.Session != nil || len(was.Command) > 0 && s.isAgent(was.Command):
		// Only its shell: the agent would begin another session.
	case !plainShell(was.Command):
		l.was.typing.command = was.Command
	}
	return l
}

func (s *Server) isAgent(command []string) bool {
	return s.opts.Agents.Identify(pty.Process{Name: filepath.Base(command[0]), Args: command}) != ""
}

// command is what the pane was opened with, also if a shell has taken its place.
func (l launch) command() []string {
	if l.restored {
		return l.was.opened
	}
	return l.Command
}

// again is what the pane starts after the server has ended its program itself.
// Nothing is typed a second time.
func (p *pane) again() launch {
	l := p.launch
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	if l.restored && !p.front.shell { // the holder had kept its command
		l = launch{Launch: api.Launch{Command: l.was.opened}, was: earlier{lostEnv: l.was.lostEnv}}
	}
	l.was.typing = typing{}
	l.Dir, l.inheritedDir, l.resume = p.knownDir(), true, false
	return l
}

// typeAhead puts the command of a restored pane before all other input, so that
// it stands alone on its line. started is the command of the shell, empty for
// the default one.
func (p *pane) typeAhead(term pty.Terminal, started []string) {
	t := p.launch.was.typing
	if len(t.command) == 0 {
		return
	}
	shell, err := term.Foreground()
	if err != nil || !shell.Own { // it runs something while it starts
		if len(started) == 0 {
			started = pty.DefaultCommand()
		}
		shell.Name = started[0]
	}
	line, exact := typedLine(t.command, programName(shell.Name))
	if line == "" {
		return
	}
	if t.enter && exact {
		line += "\r"
	} else {
		p.infoMu.Lock()
		p.front.typed = true
		p.infoMu.Unlock()
	}
	p.inMu.Lock()
	defer p.inMu.Unlock()
	p.early = slices.Insert(p.early, 0, []byte(line))
}

// touched takes note of input that is not from the server itself.
func (p *pane) touched() {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	p.front.typed = false
}

func programName(path string) string {
	return strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(filepath.Base(path)), "-"), ".exe")
}

// harmless are the arguments with which a shell only waits for commands.
var harmless = []string{"-l", "-i", "-il", "-li", "--login", "--interactive", "-nologo"}

// plainShell reports whether a pane with this command has a shell that waits for
// commands. An empty command stands for the default shell.
func plainShell(command []string) bool {
	return len(command) == 0 || isShell(programName(command[0])) &&
		!slices.ContainsFunc(command[1:], func(a string) bool { return !slices.Contains(harmless, strings.ToLower(a)) })
}

func isShell(name string) bool {
	_, ok := shellQuoting[name]
	return ok || slices.Contains([]string{"mksh", "nu", "elvish", "xonsh", "tcsh", "csh", "busybox"}, name)
}

// relays show or run what other programs do, out of sight: behind their screen
// may be a script.
var relays = []string{
	"ssh", "autossh", "mosh", "mosh-client", "et", "telnet", "docker", "podman", "nerdctl", "kubectl", "oc", "lxc", "incus",
	"machinectl", "wsl", "sudo", "doas", "su", "run0", "pkexec", "systemd-run", "script", "expect", "unbuffer",
	"tmux", "screen", "zellij", "dtach", "abduco", "watch", "viddy", "hwatch", "entr", "watchexec",
}

// noteProgram remembers the full screen program in front, after a look at it.
func (p *pane) noteProgram(term pty.Terminal, seen look) {
	found := p.fullScreen(seen)
	if found && !p.isProgram(seen.leader) {
		found = seen.alone && !crowded(term, seen.leader)
		if found {
			select {
			case <-p.quit:
				return
			case <-time.After(programSettle):
			}
			again := lookAtJob(term, p.s.opts.Agents)
			found = again.alone && again.leader.ID == seen.leader.ID && slices.Equal(again.leader.Args, seen.leader.Args) &&
				p.fullScreen(again)
		}
	}
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	switch {
	case found:
		p.front = front{shell: p.front.shell, program: seen.leader.Args, id: seen.leader.ID}
	case p.front.program != nil && p.front.end.IsZero() && !p.front.typed:
		p.front.end = time.Now()
	}
}

// isProgram recognizes the program that was found before. What it runs next to
// itself since says nothing about it.
func (p *pane) isProgram(q pty.Process) bool {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	if p.front.id == (pty.ProcessID{}) { // an earlier server has found it
		return p.front.program != nil && slices.Equal(p.front.program, q.Args)
	}
	return p.front.id == q.ID
}

// fullScreen reports whether the alternate screen can be that of the program in
// front, and whether it could be started again.
func (p *pane) fullScreen(l look) bool {
	name := programName(l.leader.Name)
	p.infoMu.Lock()
	alt, shell := p.alt, p.front.shell
	agentHere := l.front.Agent != "" || p.info.Agent != "" && !p.tracker.Behind()
	p.infoMu.Unlock()
	if !alt || agentHere || len(l.leader.Args) == 0 || isShell(name) || slices.Contains(relays, name) {
		return false
	}
	line, _ := typedLine(l.leader.Args, "sh")
	return line != "" && checkLaunch(api.Launch{Command: l.leader.Args}) == nil &&
		(l.leader.Own || shell) // else a program of the command, not one typed
}

// crowded reports whether other programs run beside the one in front. Only
// Windows needs it, which cannot tell what belongs to the same job.
func crowded(term pty.Terminal, front pty.Process) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	others, err := term.Others()
	others = slices.DeleteFunc(others, idle)
	return err != nil || len(others) > 1 || front.Own && len(others) > 0
}

// saved is what the state keeps of the pane.
func (p *pane) saved(stopping, signalled bool) state.SavedPane {
	l := p.launch
	out := state.SavedPane{
		Dir: p.lastDir(), Command: l.command(), Session: p.session(), Env: l.was.lostEnv || len(l.Env) > 0,
	}
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	out.Replaced = p.front.shell && !plainShell(out.Command)
	// A shutdown of the system ends programs shortly before the server.
	if !p.front.end.IsZero() && !signalled && (stopping || time.Since(p.front.end) >= settle) {
		p.front.program, p.front.end = nil, time.Time{}
	}
	out.Program = p.front.program
	return out
}

var (
	plainWord      = regexp.MustCompile(`^[A-Za-z0-9_./:@+,-][A-Za-z0-9_./:@+,=-]*$`)
	plainWordPower = regexp.MustCompile(`^([A-Za-z0-9_./\\][A-Za-z0-9_./\\:-]*|-[A-Za-z0-9_-]*)$`)
	plainWordCmd   = regexp.MustCompile(`^[A-Za-z0-9_.\\:-]+$`)
)

// typedLine writes a command as the user would type it into a shell, "" if that
// is not possible. exact is false if the shell may pass on other arguments.
func typedLine(command []string, shell string) (line string, exact bool) {
	rule, known := shellQuoting[shell]
	if !known {
		rule = quoteAgent // which is no rule of a shell
	}
	exact = true
	words := make([]string, len(command))
	for i, a := range command {
		if !utf8.ValidString(a) || strings.ContainsFunc(a, unicode.IsControl) {
			return "", false
		}
		if words[i] = a; isPlain(a, rule) && (i > 0 || !strings.Contains(a, "=")) {
			continue
		}
		quoted, err := quotePath(a, rule)
		if !known || err != nil {
			return "", false
		}
		if words[i] = quoted; rule == quotePowerShell && i == 0 {
			words[i] = "& " + quoted
		}
		exact = exact && !losesQuotes(a, rule)
	}
	if line = strings.Join(words, " "); len(line) > maxTyped {
		return "", false
	}
	return line, exact
}

// isPlain reports whether a word means itself without quotes.
func isPlain(word string, rule int) bool {
	switch rule {
	case quotePowerShell:
		return plainWordPower.MatchString(word)
	case quoteCmd:
		return plainWordCmd.MatchString(word)
	}
	return plainWord.MatchString(word)
}

// losesQuotes reports whether a quoted word may reach the program changed:
// Windows PowerShell drops quotes and empty arguments, and a backslash takes the
// quote behind it along.
func losesQuotes(word string, rule int) bool {
	return (rule == quotePowerShell || rule == quoteCmd) &&
		(word == "" || strings.Contains(word, `"`) || strings.HasSuffix(word, `\`))
}

// look is what a look at the foreground job has found.
type look struct {
	front  agent.Front
	leader pty.Process // the first program, empty if unknown
	alone  bool        // no other program is in the job
}
