// Package git asks the git of the host about repositories. Reading never runs code from a repository: hooks, file
// system monitors, external diff and text filters stay off, and git writes nothing and never waits for input.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// ErrMissing means that the host has no git.
var ErrMissing = errors.New("git is not installed")

// Error is a refusal of git, such as a repository that belongs to someone else.
type Error struct {
	// Text is what git said on one line.
	Text string
	// Kind is the reason where this package knows it, else nil.
	Kind error
	// code is the exit code of git, 0 where none applies.
	code int
}

func (e *Error) Error() string { return e.Text }
func (e *Error) Unwrap() error { return e.Kind }

// killDelay is how long a git that was told to stop gets to close its pipes.
const killDelay = 5 * time.Second

// unset are the variables a git that started this program may have set to name the repository.
var unset = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"}

// baseEnv is the environment of every git call: nothing asks for input, and no editor starts.
var baseEnv = []string{"GIT_TERMINAL_PROMPT=0", "GIT_EDITOR=true", "GIT_SEQUENCE_EDITOR=true", "GIT_MERGE_AUTOEDIT=no"}

// readEnv adds what keeps a reading call from writing and fetching: no lock on the index, no download of a missing
// object, and no transport, because a fetch would run the ssh command of the repository. LC_ALL=C keeps the words
// this package parses, such as those of a branch that is gone, the same on every host.
var readEnv = []string{"GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=none", "GIT_LITERAL_PATHSPECS=1", "LC_ALL=C"}

// readSettings switch off what could run a program of the repository.
func readSettings() []string {
	return []string{"--no-pager", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull}
}

// ended is how a git that ran came to its end.
type ended struct {
	code int
	said string
}

func (e ended) refusal() *Error {
	text := strings.Join(strings.Fields(e.said), " ")
	if text == "" {
		text = fmt.Sprintf("git ended with code %d", e.code)
	}
	return &Error{Text: text, code: e.code}
}

// environment is the environment of the process without the variables in unset, then extra. Names are compared
// without case, as Windows does.
func environment(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.ContainsFunc(unset, func(u string) bool { return strings.EqualFold(u, name) }) {
			env = append(env, kv)
		}
	}
	return append(env, extra...)
}

// job is one run of git. Its standard input is closed unless in is set, and its standard error is kept for ended unless
// err is set.
type job struct {
	dir      string
	env      []string
	in       io.Reader
	out, err io.Writer
	// detach takes the controlling terminal from git and what it starts, see detach.
	detach bool
	// low runs git with a low priority, see runLow.
	low bool
}

// start runs git with args, without a shell. It ends when git does, or when ctx ends and git is killed. A git that
// ends with a code is no error here, see ended.
func start(ctx context.Context, j job, args ...string) (ended, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	var said bytes.Buffer
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = j.dir, j.env, j.in, j.out, j.err
	if j.err == nil {
		cmd.Stderr = &said
	}
	if j.detach {
		detach(cmd)
	}
	cmd.WaitDelay = killDelay
	var err error
	if j.low {
		err = runLow(cmd)
	} else {
		err = cmd.Run()
	}
	end := ended{said: said.String()}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case ctx.Err() != nil:
		return end, context.Cause(ctx)
	case errors.As(err, &exit):
		end.code, err = exit.ExitCode(), nil
	case errors.Is(err, exec.ErrNotFound):
		return end, ErrMissing
	}
	return end, err
}

// look starts a git that only reads.
func look(ctx context.Context, dir string, settings []string, out io.Writer, args ...string) (ended, error) {
	line := readSettings()
	for _, s := range settings {
		line = append(line, "-c", s)
	}
	return start(ctx, job{dir: dir, env: environment(slices.Concat(baseEnv, readEnv)...), out: out}, append(line, args...)...)
}

// lowLook is look with a low priority and, where in is not nil, an input.
func lowLook(ctx context.Context, dir string, in io.Reader, out io.Writer, args ...string) (ended, error) {
	env := environment(slices.Concat(baseEnv, readEnv)...)
	return start(ctx, job{dir: dir, env: env, in: in, out: out, low: true}, append(readSettings(), args...)...)
}

// run starts a git that only reads in dir and returns its output. Any exit code beside 0 is an *Error.
func run(ctx context.Context, dir string, settings []string, args ...string) (string, error) {
	var out bytes.Buffer
	end, err := look(ctx, dir, settings, &out, args...)
	switch {
	case err != nil:
		return "", err
	case end.code != 0:
		return "", end.refusal()
	}
	return out.String(), nil
}

// noFilters are the settings that switch off every text filter the configuration names. An empty command is none.
func noFilters(ctx context.Context, dir string) ([]string, error) {
	// Without a match git ends with a code, so the one key that is always set by look stands in.
	out, err := run(ctx, dir, nil, "config", "--null", "--name-only", "--get-regexp", `^(filter\..*|core\.hookspath)$`)
	if err != nil {
		return nil, err
	}
	var settings []string
	seen := map[string]bool{}
	for _, key := range strings.Split(out, "\x00") {
		name, ok := strings.CutPrefix(key, "filter.")
		end := strings.LastIndexByte(name, '.')
		if !ok || end < 0 || seen[name[:end]] {
			continue
		}
		name = name[:end]
		seen[name] = true
		if strings.Contains(name, "=") {
			// -c ends the key at the first "=", so this filter could not be switched off.
			return nil, &Error{Text: fmt.Sprintf("the name of the text filter %q is not supported", name)}
		}
		for _, off := range []string{".clean=", ".smudge=", ".process=", ".required=false"} {
			settings = append(settings, "filter."+name+off)
		}
	}
	return settings, nil
}
