package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const loadTimeout = 10 * time.Minute

// fetchArchive downloads a, verifies its checksum and unpacks what is below its top folder into dir.
func fetchArchive(a archive, dir string) error {
	b, err := download(a.URL)
	if err != nil {
		return fmt.Errorf("%w: %v", errLoad, err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(b)); got != a.SHA256 {
		return fmt.Errorf("%w: %s: got %s, want %s", errChecksum, a.URL, got, a.SHA256)
	}
	if err := unpack(b, dir); err != nil {
		return fmt.Errorf("unpack %s: %w", a.URL, err)
	}
	return nil
}

func download(url string) ([]byte, error) {
	client := http.Client{Timeout: loadTimeout}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// unpack writes the entries of a tar.gz file into dir. Its names are not trusted: os.Root keeps every write,
// also through a link of the archive, inside dir.
func unpack(b []byte, dir string) error {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := unpackEntry(root, h, tr); err != nil {
			return fmt.Errorf("entry %q: %w", h.Name, err)
		}
	}
}

func unpackEntry(root *os.Root, h *tar.Header, r io.Reader) error {
	if h.Typeflag == tar.TypeXGlobalHeader {
		return nil
	}
	if !filepath.IsLocal(filepath.FromSlash(h.Name)) {
		return errors.New("path leaves the archive")
	}
	_, name, _ := strings.Cut(path.Clean(h.Name), "/")
	if name == "" {
		return nil
	}
	if h.Typeflag == tar.TypeDir {
		return root.MkdirAll(name, 0o755)
	}
	if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
		return err
	}
	switch h.Typeflag {
	case tar.TypeSymlink:
		return root.Symlink(h.Linkname, name)
	case tar.TypeReg:
		perm := fs.FileMode(0o644)
		if h.Mode&0o100 != 0 {
			perm = 0o755
		}
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, r)
		return errors.Join(err, f.Close())
	}
	return fmt.Errorf("unsupported type %q", h.Typeflag)
}

// git runs git in dir, untouched by a repository around it.
func git(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), loadTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.autocrlf=false"}, args...)...)
	cmd.Dir = dir
	for _, v := range os.Environ() {
		switch name, _, _ := strings.Cut(v, "="); name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE":
		default:
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir), "GIT_TERMINAL_PROMPT=0")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), nil
}

// applyPatch applies the patch file to the source in dir.
func applyPatch(dir, patch string) error {
	patch, err := filepath.Abs(patch)
	if err != nil {
		return err
	}
	_, err = git(dir, "apply", "--whitespace=nowarn", patch)
	return err
}

// gitTree fetches the commit of s into the new repository dir and returns its files.
func gitTree(dir string, s safetyNet) (tree, error) {
	if err := os.Mkdir(dir, 0o755); err != nil {
		return nil, err
	}
	if _, err := git(dir, "init", "-q", "--bare"); err != nil {
		return nil, err
	}
	if _, err := git(dir, "fetch", "-q", "--depth", "1", "--no-tags", "--", s.Repository, s.Commit); err != nil {
		return nil, fmt.Errorf("%w: %v", errLoad, err)
	}
	got, err := git(dir, "rev-parse", s.Commit+"^{tree}")
	if err != nil {
		return nil, err
	}
	if got = strings.TrimSpace(got); got != s.Tree {
		return nil, fmt.Errorf("%w: commit %s has the tree %s, want %s", errChecksum, s.Commit, got, s.Tree)
	}
	list, err := git(dir, "ls-tree", "-r", "-z", s.Commit)
	if err != nil {
		return nil, err
	}
	t := tree{}
	for line := range strings.SplitSeq(strings.TrimSuffix(list, "\x00"), "\x00") {
		meta, name, ok := strings.Cut(line, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || fields[1] != "blob" {
			return nil, fmt.Errorf("unsupported entry in the tree: %q", line)
		}
		t[name] = entry{fields[0], fields[2]}
	}
	return t, nil
}
