package transfer

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Local is the Side of the machine this client runs on. It needs no server there and has the rights of the user.
func Local() Side {
	return &exchange.Files{Open: func(at api.FilesAt) (*files.Tree, string, error) {
		if !filepath.IsAbs(at.Root) {
			return nil, "", fmt.Errorf("%w: the root is not an absolute path", state.ErrInvalid)
		}
		root := filepath.Clean(at.Root)
		tree, err := files.Open(root)
		if err != nil {
			return nil, "", exchange.Refused(err)
		}
		return tree, root, nil
	}}
}

// Chosen are entries below a folder of this machine, as an Order names them.
type Chosen struct {
	Root  string
	Paths []string
}

// Choose sorts paths of this machine for orders, one for each drive. It counts those that cannot be copied: whole
// drives, and names that are not valid text.
func Choose(paths []string) (out []Chosen, unfit int) {
	var usable []string
	dirs := map[string]string{} // where the folder of an entry really is
	for _, p := range paths {
		p = filepath.Clean(p)
		if dir := filepath.Dir(p); filepath.IsAbs(p) && dir != p && utf8.ValidString(p) {
			usable, dirs[dir] = append(usable, p), dir
		} else {
			unfit++
		}
	}
	if len(dirs) > 1 { // a link on the way from the common folder could lead out of it
		for dir := range dirs {
			if real, err := filepath.EvalSymlinks(dir); err == nil && utf8.ValidString(real) {
				dirs[dir] = real
			}
		}
	}
	at := map[string]int{} // by drive
	for _, p := range usable {
		dir := dirs[filepath.Dir(p)]
		drive := strings.ToLower(filepath.VolumeName(dir))
		i, ok := at[drive]
		if !ok {
			i = len(out)
			at[drive], out = i, append(out, Chosen{Root: dir})
		}
		for !within(out[i].Root, dir) {
			out[i].Root = filepath.Dir(out[i].Root)
		}
	}
	for _, p := range usable {
		dir := dirs[filepath.Dir(p)]
		one := &out[at[strings.ToLower(filepath.VolumeName(dir))]]
		rel, _ := filepath.Rel(one.Root, filepath.Join(dir, filepath.Base(p))) // it is within
		one.Paths = append(one.Paths, filepath.ToSlash(rel))
	}
	return out, unfit
}

// within reports whether dir is root or lies below it. Above the root of a drive there is nothing more.
func within(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	return err == nil && filepath.IsLocal(rel) || filepath.Dir(root) == root
}
