package overview

// What only the overview reads from git. The kit has the rest.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/githost"
)

// commitFile is a regular file of a commit. Path is untrusted.
type commitFile struct{ ID, Path string }

// gitEnd is how a git that ran came to its end.
type gitEnd struct {
	code int
	said string
}

func (e gitEnd) refusal() *git.Error {
	text := strings.Join(strings.Fields(e.said), " ")
	if text == "" {
		text = fmt.Sprintf("git ended with code %d", e.code)
	}
	return &git.Error{Text: text}
}

// look starts a git that only reads in root, and once more where its output may lack the end.
func look(ctx context.Context, h git.Host, root string, args ...string) (string, gitEnd, error) {
	for again := false; ; again = true {
		var out, said bytes.Buffer
		c := git.ReadCall(h, githost.Path(root), args...)
		c.Stdout, c.Stderr = &out, &said
		code, err := h.Run(ctx, c)
		if !errors.Is(err, git.ErrHeld) || again {
			return out.String(), gitEnd{code, said.String()}, err
		}
		if ctx.Err() != nil {
			return "", gitEnd{}, context.Cause(ctx)
		}
	}
}

// readOut is look for a git that must end with 0.
func readOut(ctx context.Context, h git.Host, root string, args ...string) (string, error) {
	out, end, err := look(ctx, h, root, args...)
	switch {
	case err != nil:
		return "", err
	case end.code != 0:
		return "", end.refusal()
	}
	return out, nil
}

// headCommit returns the commit checked out in root, empty if there is none.
func headCommit(ctx context.Context, h git.Host, root string) (string, error) {
	out, end, err := look(ctx, h, root, "rev-parse", "--verify", "-q", "HEAD^{commit}")
	switch {
	case err != nil:
		return "", err
	case end.code == 1 && end.said == "":
		return "", nil
	case end.code != 0:
		return "", end.refusal()
	}
	return strings.TrimSpace(out), nil
}

// commonDir is the folder of the repository that all its working trees share, empty if it cannot be told.
func commonDir(root string) string {
	own := filepath.Join(root, ".git")
	if info, err := os.Stat(own); err != nil {
		return ""
	} else if !info.IsDir() {
		link, err := os.ReadFile(own)
		to, ok := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir: ")
		if err != nil || !ok {
			return ""
		}
		own = from(root, to)
	}
	if to, err := os.ReadFile(filepath.Join(own, "commondir")); err == nil {
		return from(own, strings.TrimSpace(string(to)))
	}
	return own
}

func from(dir, path string) string {
	path = filepath.FromSlash(path)
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

// partial reports whether root is a partial clone, which lacks some objects on purpose.
func partial(ctx context.Context, h git.Host, root string) bool {
	out, err := readOut(ctx, h, root, "config", "--get-regexp", `^remote\..*\.promisor$`)
	return err == nil && out != ""
}

// weekly returns how many commits that lead to the one checked out were made in each of the weeks before now, the
// oldest week first. There must be a commit.
func weekly(ctx context.Context, h git.Host, root string, now time.Time, weeks int) ([]int, error) {
	const week = 7 * 24 * time.Hour
	// shortcut: only the newest 20000 commits of the time count, raise it if a repository is that busy.
	out, err := readOut(ctx, h, root, "log", "--no-show-signature", "--max-count=20000", "--format=%ct",
		"--since="+now.Add(-time.Duration(weeks)*week).UTC().Format(time.RFC3339), "--end-of-options", "HEAD", "--")
	if err != nil {
		return nil, err
	}
	counts := make([]int, weeks)
	for _, field := range strings.Fields(out) {
		seconds, err := strconv.ParseInt(field, 10, 64)
		if err != nil {
			return nil, err
		}
		if ago := int(max(now.Sub(time.Unix(seconds, 0)), 0) / week); ago < weeks {
			counts[weeks-1-ago]++
		}
	}
	return counts, nil
}

// commitFiles returns the regular files of commit, without links and submodules.
func commitFiles(ctx context.Context, h git.Host, root, commit string) ([]commitFile, error) {
	out, err := readOut(ctx, h, root, "ls-tree", "-r", "-z", "--full-tree", commit)
	if err != nil {
		return nil, err
	}
	var files []commitFile
	for _, entry := range strings.Split(out, "\x00") {
		// "<mode> <type> <id>\t<path>"
		head, path, ok := strings.Cut(entry, "\t")
		if f := strings.Fields(head); ok && len(f) == 3 && strings.HasPrefix(f[0], "100") {
			files = append(files, commitFile{ID: f[2], Path: path})
		}
	}
	return files, nil
}

// blobs hands the content of each of ids to each, in one git. The data is valid during the call only and nil for a
// content of more than limit bytes. A content the repository does not have, which is never fetched, is not handed
// over.
func blobs(ctx context.Context, h git.Host, root string, ids []string, limit int, each func(id string, data []byte)) error {
	n, err := batch(ctx, h, root, ids, limit, each)
	if !errors.Is(err, git.ErrHeld) {
		return err
	}
	// Git answers in the order of ids, so another run takes up behind the last answer that came whole.
	if n < len(ids) {
		more, err := batch(ctx, h, root, ids[n:], limit, each)
		if n += more; n < len(ids) || !errors.Is(err, git.ErrHeld) {
			return err
		}
	}
	return nil
}

// batch is one run of git for blobs. It also returns how many of ids git answered in full.
func batch(ctx context.Context, h git.Host, root string, ids []string, limit int, each func(id string, data []byte)) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	pr, pw := io.Pipe()
	type result struct {
		end gitEnd
		err error
	}
	done := make(chan result, 1)
	var said bytes.Buffer
	c := git.ReadCall(h, githost.Path(root), "cat-file", "--batch")
	c.Stdin, c.Stdout, c.Stderr = strings.NewReader(strings.Join(ids, "\n")+"\n"), pw, &said
	go func() {
		code, err := h.Run(ctx, c)
		_ = pw.Close()
		done <- result{gitEnd{code, said.String()}, err}
	}()
	n, read := readBatch(bufio.NewReader(pr), limit, each)
	_ = pr.CloseWithError(errors.New("no more is read"))
	r := <-done
	switch {
	case r.err != nil:
		return n, r.err
	case r.end.code != 0 && !partial(ctx, h, root):
		// An old git that cannot switch off the fetch of a missing object ends here in a partial clone.
		return n, r.end.refusal()
	case r.end.code != 0:
		return n, nil
	}
	return n, read
}

// readBatch reads the answers of cat-file --batch and returns how many came whole.
func readBatch(r *bufio.Reader, limit int, each func(id string, data []byte)) (int, error) {
	var buf []byte
	for n := 0; ; n++ {
		head, err := r.ReadString('\n')
		if errors.Is(err, io.EOF) {
			return n, nil
		}
		if err != nil {
			return n, err
		}
		f := strings.Fields(head)
		if len(f) != 3 {
			continue // "<id> missing"
		}
		size, err := strconv.Atoi(f[2])
		if err != nil {
			return n, err
		}
		if size > limit {
			if _, err := r.Discard(size + 1); err != nil {
				return n, err
			}
			each(f[0], nil)
			continue
		}
		if cap(buf) < size+1 {
			buf = make([]byte, size+1)
		}
		if _, err := io.ReadFull(r, buf[:size+1]); err != nil {
			return n, err
		}
		each(f[0], buf[:size])
	}
}
