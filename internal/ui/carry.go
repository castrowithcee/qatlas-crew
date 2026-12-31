package ui

import (
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// pasteFiles puts the remembered entries into the folder marked of in on a machine, or into in itself if that is "".
// Pasting on one of the entries themselves puts them beside it.
func (m *Model) pasteFiles(machine string, in api.FilesAt, marked string) {
	c := m.transfers.copied
	if c == nil {
		m.hintSay("Nothing copied")
		return
	}
	if into := path.Join(in.Path, marked); marked != "" && !c.holds(machine, api.FilesAt{Root: in.Root, Path: into}) {
		in.Path = into
	}
	if m.carryFiles(c, machine, in, c.cut) && c.moves(machine, in) {
		m.transfers.copied = nil // they are no longer where they were
	}
}

// filesOf are entries of one root of a machine.
func filesOf(machine string, at []api.FilesAt) *copiedFiles {
	c := &copiedFiles{machine: machine, root: at[0].Root}
	for _, one := range at {
		c.paths = append(c.paths, one.Path)
	}
	return c
}

// at is where entry i of c is.
func (c *copiedFiles) at(i int) api.FilesAt { return api.FilesAt{Root: c.root, Path: c.paths[i]} }

// holds reports that at is one of the entries, whichever root it is named by.
func (c *copiedFiles) holds(machine string, at api.FilesAt) bool {
	for i := range c.paths {
		if c.machine == machine && folderOf(c.at(i)) == folderOf(at) {
			return true
		}
	}
	return false
}

// canMove reports that entries which are to move into the folder in of a machine can: between machines, and between the
// drives of one with Windows, files are only copied.
func (c *copiedFiles) canMove(machine string, in api.FilesAt) bool {
	_, ok := commonRoot(c.root, in.Root)
	return ok && c.machine == machine
}

func (c *copiedFiles) moves(machine string, in api.FilesAt) bool {
	return c.cut && c.canMove(machine, in)
}

// carryFiles puts entries into the folder in of a machine, and reports whether it began. With move it moves them where
// that is possible. Names that are taken are asked about, and what happens within a machine can be undone.
func (m *Model) carryFiles(c *copiedFiles, machine string, in api.FilesAt, move bool) bool {
	o := c.order(machine, in, move)
	if len(o.Paths) == 0 {
		m.hintSay("They are in that folder already")
		return false
	}
	began := m.order(o)
	if began && move && !o.Move {
		m.hintSay("Only copied, the originals stay: files move only within a machine or drive")
	}
	return began
}

// order is what puts the entries into the folder in of a machine. Entries that move are left out if they are there
// already.
func (c *copiedFiles) order(machine string, in api.FilesAt, move bool) transfer.Order {
	o := transfer.Order{From: transfer.Place{Machine: c.machine, At: api.FilesAt{Root: c.root}},
		To: transfer.Place{Machine: machine, At: in}, Paths: c.paths}
	if !move || !c.canMove(machine, in) {
		return o
	}
	// A move is below one root.
	root, _ := commonRoot(c.root, in.Root)
	o.From.At.Root, o.To.At = root, api.FilesAt{Root: root, Path: belowRoot(root, in)}
	o.Move, o.Paths = true, nil
	for i := range c.paths {
		if p := belowRoot(root, c.at(i)); parentPath(p) != o.To.At.Path {
			o.Paths = append(o.Paths, p)
		}
	}
	return o
}

// swallows reports that the folder in of a machine is one of the entries or lies in one.
func (c *copiedFiles) swallows(machine string, in api.FilesAt) bool {
	folder := wholePath(folderOf(in))
	for i := range c.paths {
		if one := wholePath(folderOf(c.at(i))); c.machine == machine && one.shared(folder) == len(one) {
			return true
		}
	}
	return false
}

func parentPath(p string) string {
	if dir := path.Dir(p); dir != "." {
		return dir
	}
	return ""
}

// commonRoot is the deepest folder that holds the roots a and b. Two drives of Windows have none. A folder further up
// would do too, but the server follows no link that leads out of the root, and one may be on the way to both.
func commonRoot(a, b string) (string, bool) {
	parts := wholePath(a)
	n := parts.shared(wholePath(b))
	switch {
	case n == 0:
		return "", false
	case n == len(parts):
		return a, true
	}
	separator := parts[0][len(parts[0])-1:]
	return parts[0] + strings.Join(parts[1:n], separator), true
}

// pathParts are the top of the disk and the names of a whole path, as its machine writes them.
type pathParts []string

func wholePath(p string) pathParts {
	top := diskOf(p)
	if top == "" {
		return nil
	}
	separators := "/"
	if top != "/" {
		separators = `/\`
	}
	names := strings.FieldsFunc(p[min(len(top), len(p)):], func(r rune) bool { return strings.ContainsRune(separators, r) })
	return append(pathParts{top}, names...)
}

// shared is how many parts both begin with. Windows does not tell upper from lower case.
func (p pathParts) shared(o pathParts) (n int) {
	for n < min(len(p), len(o)) && (p[n] == o[n] || p[0] != "/" && strings.EqualFold(p[n], o[n])) {
		n++
	}
	return n
}

// diskOf is the top of the disk of a whole path: /, C:\ or \\server\share\.
func diskOf(root string) string {
	switch {
	case strings.HasPrefix(root, "/"):
		return "/"
	case len(root) >= 2 && root[1] == ':':
		return root[:2] + `\`
	case strings.HasPrefix(root, `\\`):
		if parts := strings.SplitN(root[2:], `\`, 3); len(parts) > 1 {
			return `\\` + parts[0] + `\` + parts[1] + `\`
		}
	}
	return ""
}

// belowRoot is the path of at below root, which holds it.
func belowRoot(root string, at api.FilesAt) string {
	return strings.Join(wholePath(folderOf(at))[len(wholePath(root)):], "/")
}
