package git

import (
	"context"
	"os"
	"slices"
	"strings"
)

// changeEnv is the environment of a git that changes something: the paths are paths, not patterns. Unlike a reading
// call it keeps the text filters of the repository, since without them the index would hold something else than git
// add puts there.
var changeEnv = []string{"GIT_LITERAL_PATHSPECS=1"}

// noHooks is for the calls that change the index only. A commit, a switch, a pull and a push run the hooks, as a person
// expects in a shell.
var noHooks = []string{"-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false"}

// actEnv is the environment of a git that may reach a remote or run hooks. Nobody would see a question, so nothing may
// ask: not git, not ssh, not gpg and not a helper that opens a window. Credentials come from what the host has, such as
// a helper or an agent. Together with detach this holds on every system, because a program that finds no terminal
// (Unix) or no answer to a question from its settings (Windows) fails and does not wait.
var actEnv = []string{"GIT_ASKPASS=", "SSH_ASKPASS=", "SSH_ASKPASS_REQUIRE=never", "GCM_INTERACTIVE=never", "GPG_TTY="}

// sshEnv makes ssh refuse a question, without taking the ssh command of the person: where GIT_SSH_COMMAND, GIT_SSH or
// core.sshCommand name one, that stays as it is, since it may be another program than ssh and have its own way.
func sshEnv(ctx context.Context, root string) []string {
	if os.Getenv("GIT_SSH_COMMAND") != "" || os.Getenv("GIT_SSH") != "" {
		return nil
	}
	out, err := run(ctx, root, nil, "config", "--default", "", "--get", "core.sshCommand")
	if err != nil || strings.TrimSpace(out) != "" {
		return nil
	}
	return []string{"GIT_SSH_COMMAND=ssh -o BatchMode=yes"}
}

// act runs a git that may reach a remote or run hooks. Each line of the standard output also goes to seen, where that
// is not nil.
func act(ctx context.Context, root string, r Report, seen func(string), args ...string) error {
	said := &talk{Report: r}
	out, errs := &lines{take: func(line string) {
		if seen != nil {
			seen(line)
		}
		said.take(line)
	}}, &lines{take: said.take}
	env := environment(slices.Concat(baseEnv, actEnv, sshEnv(ctx, root))...)
	end, err := startOnce(ctx, job{dir: root, env: env, out: out, err: errs, detach: true}, slices.Concat([]string{"--no-pager", "-c", "core.fsmonitor=false"}, args)...)
	out.end()
	errs.end()
	switch {
	case err != nil:
		return err
	case end.code == 0:
		return nil
	case said.text() == "":
		return end.refusal()
	}
	return &Error{Text: said.text(), code: end.code}
}
