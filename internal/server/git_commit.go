package server

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
)

const (
	// commitDeadline is how long the hooks and the signing of a commit may take.
	commitDeadline = 2 * time.Minute
	// maxMessage bounds a commit message, and maxOutput what is kept of the hooks.
	maxMessage = 64 << 10
	maxOutput  = 32 << 10
)

func init() {
	methods[api.MethodGitCommitLast] = handle((*client).gitCommitLast)
	methods[api.MethodGitCommitCreate] = handle((*client).gitCommitCreate)
}

func (c *client) gitCommitLast(p api.GitAt) (any, error) {
	return c.repoLater(p, func(ctx context.Context, root string) (any, error) {
		last, err := git.LastCommit(ctx, githost.Local, githost.Path(root))
		if err != nil {
			return nil, err
		}
		return api.GitLast{Message: clip(last.Message, maxMessage), Published: last.Remote}, nil
	})
}

// tail keeps the end of what is written to it.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > maxOutput {
		t.b = append(t.b[:0], t.b[len(t.b)-maxOutput:]...)
	}
	return len(p), nil
}

func (c *client) gitCommitCreate(p api.GitCommitCreate) (any, error) {
	if strings.TrimSpace(p.Message) == "" || len(p.Message) > maxMessage {
		return nil, invalid("the commit message is empty or too long")
	}
	ctx, cancel := context.WithTimeout(context.Background(), commitDeadline)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		out, err := c.commitNow(ctx, p)
		if err != nil {
			return nil, gitError(err)
		}
		return out, nil
	})
}

func (c *client) commitNow(ctx context.Context, p api.GitCommitCreate) (api.GitCommitted, error) {
	root, err := c.repository(p.GitAt)
	if err != nil {
		return api.GitCommitted{}, err
	}
	unlock, err := c.s.lockRepo(ctx, root)
	if err != nil {
		return api.GitCommitted{}, err
	}
	defer unlock()
	n, err := readNow(ctx, root)
	if err != nil {
		return api.GitCommitted{}, err
	}
	if stagedRevision(n.work, n.staged) != p.Staged {
		return api.GitCommitted{}, invalid("what is staged has changed, look at it again")
	}
	run := git.Commit
	if p.Amend {
		last, err := git.LastCommit(ctx, githost.Local, githost.Path(root))
		if err != nil {
			return api.GitCommitted{}, err
		}
		if last.Remote && !p.Rewrite {
			return api.GitCommitted{Status: api.CommitPublished}, nil
		}
		run = git.Amend
	}
	said := &tail{}
	summary, err := run(ctx, githost.Local, githost.Path(root), p.Message, said)
	var refused *git.Error
	switch {
	case err == nil:
		first, _, _ := strings.Cut(summary, "\n")
		return api.GitCommitted{Status: api.CommitDone, Summary: clip(first, maxGitLine)}, nil
	case errors.Is(err, context.DeadlineExceeded):
		return failedCommit(said, "", "Git did not finish, a hook or the signing may wait for input. Run git commit in a pane."), nil
	case errors.As(err, &refused):
		return failedCommit(said, refused.Text, inputHint(string(said.b)+refused.Text)), nil
	}
	return api.GitCommitted{}, err
}

func failedCommit(said *tail, why, hint string) api.GitCommitted {
	text := strings.TrimRight(strings.ToValidUTF8(string(said.b), "?"), "\n")
	if text == "" {
		text = why
	}
	out := api.GitCommitted{Status: api.CommitFailed, Hint: hint}
	if text != "" {
		out.Output = strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	}
	return out
}

// inputHint is the next step where git or a program it started wanted to ask something.
func inputHint(said string) string {
	for _, sign := range []string{"failed to sign", "passphrase", "/dev/tty", "terminal prompts disabled"} {
		if strings.Contains(said, sign) {
			return "Nothing can ask for input here. Unlock the signing key (ssh-add or gpg-agent), or run git commit in a pane."
		}
	}
	return ""
}
