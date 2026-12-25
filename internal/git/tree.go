package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strconv"
	"strings"
)

// File is a regular file of a commit. Path is untrusted.
type File struct{ ID, Path string }

// HeadCommit returns the commit checked out in root, empty if there is none.
func HeadCommit(ctx context.Context, root string) (string, error) {
	var out bytes.Buffer
	end, err := look(ctx, root, nil, &out, "rev-parse", "--verify", "-q", "HEAD^{commit}")
	switch {
	case err != nil:
		return "", err
	case end.code == 1 && end.said == "":
		return "", nil
	case end.code != 0:
		return "", end.refusal()
	}
	return strings.TrimSpace(out.String()), nil
}

// CommonDir is the folder of the repository that all its working trees share, empty if it cannot be told.
func CommonDir(root string) string {
	_, common := gitDirs(root)
	return common
}

// Partial reports whether root is a partial clone, which lacks some objects on purpose.
func Partial(ctx context.Context, root string) bool {
	out, err := run(ctx, root, nil, "config", "--get-regexp", `^remote\..*\.promisor$`)
	return err == nil && out != ""
}

// Files returns the regular files of commit, without links and submodules. It runs with low priority.
func Files(ctx context.Context, root, commit string) ([]File, error) {
	var out bytes.Buffer
	j := readJob(root)
	j.low = true
	end, err := startTwice(ctx, j, &out, append(readSettings(), "ls-tree", "-r", "-z", "--full-tree", commit)...)
	switch {
	case err != nil:
		return nil, err
	case end.code != 0:
		return nil, end.refusal()
	}
	var files []File
	for _, entry := range strings.Split(out.String(), "\x00") {
		// "<mode> <type> <id>\t<path>"
		head, path, ok := strings.Cut(entry, "\t")
		if f := strings.Fields(head); ok && len(f) == 3 && strings.HasPrefix(f[0], "100") {
			files = append(files, File{ID: f[2], Path: path})
		}
	}
	return files, nil
}

// Blobs hands the content of each of ids to each, in one git with low priority. The data is valid during the call only
// and nil for a content of more than limit bytes. A content the repository does not have, which is never fetched, is
// not handed over.
func Blobs(ctx context.Context, root string, ids []string, limit int, each func(id string, data []byte)) error {
	n, err := blobs(ctx, root, ids, limit, each)
	if !errors.Is(err, exec.ErrWaitDelay) {
		return err
	}
	// Git answers in the order of ids, so another run takes up behind the last answer that came whole.
	if n < len(ids) {
		more, err := blobs(ctx, root, ids[n:], limit, each)
		if n += more; n < len(ids) || !errors.Is(err, exec.ErrWaitDelay) {
			return err
		}
	}
	return nil
}

// blobs is one run of git for Blobs. It also returns how many of ids git answered in full.
func blobs(ctx context.Context, root string, ids []string, limit int, each func(id string, data []byte)) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	pr, pw := io.Pipe()
	type result struct {
		end ended
		err error
	}
	done := make(chan result, 1)
	j := readJob(root)
	j.in, j.out, j.low = strings.NewReader(strings.Join(ids, "\n")+"\n"), pw, true
	go func() {
		end, err := start(ctx, j, append(readSettings(), "cat-file", "--batch")...)
		_ = pw.Close()
		done <- result{end, err}
	}()
	n, read := readBatch(bufio.NewReader(pr), limit, each)
	_ = pr.CloseWithError(errors.New("no more is read"))
	r := <-done
	switch {
	case r.err != nil:
		return n, r.err
	case r.end.code != 0 && !Partial(ctx, root):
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
