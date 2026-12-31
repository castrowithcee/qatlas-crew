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
	from, to := transfer.Place{Machine: c.machine, At: api.FilesAt{Root: c.root}}, transfer.Place{Machine: machine, At: in}
	if !move || !c.canMove(machine, in) {
		began := m.transfer(from, to, c.paths)
		if began && move {
			m.hintSay("Only copied, the originals stay: files move only within a machine or drive")
		}
		return began
	}
	// A move is below one root.
	root, _ := commonRoot(c.root, in.Root)
	from.At.Root, to.At = root, api.FilesAt{Root: root, Path: belowRoot(root, in)}
	var paths []string
	for i := range c.paths {
		if p := belowRoot(root, c.at(i)); parentPath(p) != to.At.Path {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		m.hintSay("They are in that folder already")
		return false
	}
	return m.order(transfer.Order{From: from, To: to, Paths: paths, Move: true})
}

func parentPath(p string) string {
	if dir := path.Dir(p); dir != "." {
		return dir
	}
	return ""
}

// commonRoot is a folder that holds the roots a and b: one of them, or else the top of the disk. Two drives of Windows
// have none.
func commonRoot(a, b string) (string, bool) {
	top := diskOf(a)
	switch {
	case top == "" || !strings.EqualFold(top, diskOf(b)):
		return "", false
	case holdsFolder(a, b):
		return a, true
	case holdsFolder(b, a):
		return b, true
	}
	return top, true
}

// diskOf is the top of the disk of a whole path, as its machine writes it: /, C:\ or \\server\share\.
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

func holdsFolder(folder, other string) bool {
	separator := diskOf(folder)[len(diskOf(folder))-1:]
	return other == folder || strings.HasPrefix(other, strings.TrimSuffix(folder, separator)+separator)
}

// belowRoot is the path of at below root, which holds it.
func belowRoot(root string, at api.FilesAt) string {
	whole := folderOf(at)
	if !strings.HasPrefix(root, "/") {
		whole, root = strings.ReplaceAll(whole, `\`, "/"), strings.ReplaceAll(root, `\`, "/")
	}
	return strings.TrimPrefix(whole[min(len(root), len(whole)):], "/")
}
