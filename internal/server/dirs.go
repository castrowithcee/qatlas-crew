package server

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// maxDirs is how many folders one answer holds.
	maxDirs = 1000
	// maxScanned bounds the entries of a folder that are looked at.
	maxScanned = 20_000
)

func init() { methods[api.MethodDirList] = handle((*client).dirList) }

// dirList runs on the goroutine of the asking client and takes no lock, so a
// slow disk holds up nobody else.
func (c *client) dirList(p api.DirList) (any, error) {
	if runtime.GOOS == "windows" && (p.Path == api.DirDrives || p.Path == `\`) {
		return drives(), nil
	}
	dir := p.Path
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, invalid("there is no home folder")
		}
		dir = home
	}
	if !validDir(dir) {
		return nil, invalid("the directory is not an absolute path")
	}
	return listDirs(filepath.Clean(dir))
}

func listDirs(dir string) (api.Dirs, error) {
	entries, more, err := readEntries(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return api.Dirs{}, fmt.Errorf("%w: no such folder", state.ErrNotFound)
	}
	if err != nil {
		return api.Dirs{}, invalid("cannot read the folder")
	}
	out := api.Dirs{Path: dir, Parent: parentDir(dir), Repo: githost.IsRoot(dir), Dirs: []api.Dir{}, Truncated: more}
	for _, e := range entries {
		name := e.Name()
		path := filepath.Join(dir, name)
		if isName(name) && len(path) <= maxDir && isDir(path, e) {
			out.Dirs = append(out.Dirs, api.Dir{Name: name, Path: path})
		}
	}
	slices.SortFunc(out.Dirs, func(a, b api.Dir) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Name, b.Name))
	})
	if len(out.Dirs) > maxDirs {
		out.Dirs, out.Truncated = out.Dirs[:maxDirs], true
	}
	for i := range out.Dirs {
		out.Dirs[i].Repo = githost.IsRoot(out.Dirs[i].Path)
	}
	return out, nil
}

// readEntries reads at most maxScanned entries. more says that some are left.
func readEntries(dir string) (entries []fs.DirEntry, more bool, err error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	entries, err = f.ReadDir(maxScanned + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, false, err
	}
	if len(entries) > maxScanned {
		return entries[:maxScanned], true, nil
	}
	return entries, false, nil
}

// isName refuses what cannot travel as it is or cannot be a directory of a pane.
func isName(name string) bool {
	return utf8.ValidString(name) && !strings.ContainsFunc(name, unicode.IsControl)
}

// isDir also follows links, and junctions, which Go reports as irregular.
func isDir(path string, e fs.DirEntry) bool {
	if e.Type()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
		return e.IsDir()
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func parentDir(dir string) string {
	if parent := filepath.Dir(dir); parent != dir {
		return parent
	}
	if runtime.GOOS == "windows" {
		return api.DirDrives
	}
	return ""
}

func drives() api.Dirs {
	out := api.Dirs{Path: api.DirDrives, Dirs: []api.Dir{}}
	for letter := 'A'; letter <= 'Z'; letter++ {
		root := string(letter) + `:\`
		if _, err := os.Stat(root); err == nil {
			out.Dirs = append(out.Dirs, api.Dir{Name: root, Path: root, Repo: githost.IsRoot(root)})
		}
	}
	return out
}
