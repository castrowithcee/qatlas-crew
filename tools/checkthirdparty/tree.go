package main

import (
	"crypto/sha1"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
)

// The modes of files in a Git tree.
const (
	modeFile = "100644"
	modeExec = "100755"
	modeLink = "120000"
)

// entry is a file as Git records it: its mode and the name of its blob.
type entry struct{ mode, hash string }

// tree maps slash separated paths to their files.
type tree map[string]entry

func (t tree) dropExec() {
	for name, e := range t {
		if e.mode == modeExec {
			t[name] = entry{modeFile, e.hash}
		}
	}
}

func blob(b []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return fmt.Sprintf("%x", h.Sum(nil))
}

// readTree reads the files below dir without following links. A missing dir has no files.
func readTree(dir string) (tree, error) {
	t := tree{}
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", dir)
	}
	err = filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, file)
		if err != nil {
			return err
		}
		e, err := readEntry(file, d)
		t[filepath.ToSlash(rel)] = e
		return err
	})
	return t, err
}

func readEntry(file string, d fs.DirEntry) (entry, error) {
	if d.Type()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(file)
		return entry{modeLink, blob([]byte(filepath.ToSlash(target)))}, err
	}
	if !d.Type().IsRegular() {
		return entry{}, fmt.Errorf("%s is neither a file nor a link", file)
	}
	info, err := d.Info()
	if err != nil {
		return entry{}, err
	}
	b, err := os.ReadFile(file)
	mode := modeFile
	if info.Mode()&0o100 != 0 {
		mode = modeExec
	}
	return entry{mode, blob(b)}, err
}

// compare returns one line for every file of got that is not as in want, in the order of the paths.
func compare(prefix string, want, got tree) []string {
	all := maps.Clone(want)
	maps.Copy(all, got)
	var out []string
	for _, name := range slices.Sorted(maps.Keys(all)) {
		w, inWant := want[name]
		g, inGot := got[name]
		file := path.Join(prefix, name)
		switch {
		case !inGot:
			out = append(out, "missing: "+file)
		case !inWant:
			out = append(out, "extra: "+file)
		case w.hash != g.hash:
			out = append(out, "changed: "+file)
		// Windows has no permission to execute.
		case w.mode != g.mode && (runtime.GOOS != "windows" || w.mode == modeLink || g.mode == modeLink):
			out = append(out, fmt.Sprintf("mode changed: %s is %s, the original %s", file, g.mode, w.mode))
		}
	}
	return out
}
