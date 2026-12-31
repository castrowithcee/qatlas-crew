package ui

import (
	"cmp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// What the user does with a path in a terminal. It only ever shows a file or folder: the text there is not to be
// trusted.

// menuWait is how long a menu waits to learn whether a path was clicked.
const menuWait = 300 * time.Millisecond

// MarkShower is an area of files that can mark one of them.
type MarkShower interface {
	DirShower
	// MarkEntry marks an entry of the folder that ShowDir or ShowFolder was given last.
	MarkEntry(name string)
}

// leavesLinks reports a terminal that opens links and paths on Ctrl+click itself and passes the click on all the same.
// VS Code and others with xterm.js do, but on a Mac with Cmd, which does not arrive here.
func leavesLinks(goos, program, version string) bool {
	return goos != "darwin" && (program == "vscode" || strings.HasPrefix(version, "xterm.js"))
}

// colorPaths gives the paths in a drawn pane the accent color.
func (m *Model) colorPaths(c *canvas, t tile) {
	if !m.findsPaths() {
		return
	}
	accent := c.reduce(look.Current().Accent.Fg)
	for _, k := range m.pathsOf(t.id).on(t.screen) {
		restyle(c, t, k.Spans, func(s *uv.Style, from *proto.Cell) {
			const own = proto.AttrInverse | proto.AttrInvisible | proto.AttrMatch | proto.AttrCurrentMatch
			switch {
			case from.Attrs&own != 0 || s.Attrs&uv.AttrReverse != 0: // or it is selected
			case accent == nil || from.Bg.Kind != proto.ColorDefault && !look.Readable(accent, s.Bg): // on a color of the program
				s.Underline = cmp.Or(s.Underline, uv.UnderlineSingle)
			default:
				s.Fg = accent
			}
		})
	}
}

// restyle changes how cells of a drawn pane look. change also gets the cell as the program wrote it.
func restyle(c *canvas, t tile, spans []api.LinkSpan, change func(s *uv.Style, from *proto.Cell)) {
	cols := int(t.screen.Cols)
	for _, span := range spans {
		row := span.Row - t.skip
		if row < 0 || row >= rows(t) {
			continue
		}
		for x := max(span.Start, 0); x <= min(span.End, cols-1, t.inner.Width-1); x++ {
			drawn := c.CellAt(t.inner.X+x, t.inner.Y+row)
			if drawn == nil || drawn.Width == 0 {
				continue
			}
			changed := *drawn
			change(&changed.Style, &t.screen.Cells[span.Row*cols+x])
			c.Buffer.SetCell(t.inner.X+x, t.inner.Y+row, &changed)
		}
	}
}

// lateMenu opens a menu that has waited long enough.
type lateMenu struct{ open func(*api.PanePath) }

func (l lateMenu) fire(*Model) { l.open(nil) }

// screenMenu opens the menu of a pane that was clicked at a cell, with what can be done with a path there first.
func (m *Model) screenMenu(was *proto.Screen, at api.PaneCell, x, y int) {
	opened, on := false, m.client
	m.paths.menu = true
	open := func(p *api.PanePath) {
		if opened {
			return
		}
		opened, m.paths.menu = true, false
		if m.pop != nil || !on.still() {
			return
		}
		id := state.ID(at.Pane)
		if p == nil {
			m.paneMenu(id, x, y)
		} else {
			m.paneMenu(id, x, y, m.foundEntries(id, *p)...)
		}
	}
	if m.findPath(was, at, open); !opened {
		m.later = append(m.later, m.after(menuWait, func(time.Time) tea.Msg { return lateMenu{open} }))
	}
}

func (m *Model) foundEntries(id state.ID, p api.PanePath) []entry {
	from := m.machine.now
	return []entry{
		{label: "Open", run: func(m *Model) { m.openPath(id, p) }, as: "Open entry"},
		{label: "Show in Files", run: func(m *Model) { m.showPath(id, p) }, as: "Files"},
		{label: "Copy path", run: func(m *Model) { m.copyPath(from, p.Path) }},
		sep,
	}
}

// openPath shows a file that a pane names in a tab beside it, at its line, and a folder in the Files window.
func (m *Model) openPath(id state.ID, p api.PanePath) {
	if p.Kind == api.FileKindDir {
		m.showInWindow(p.Path, "")
		return
	}
	m.focusPane(id)
	m.client.Ordered(func() {
		at, ok := m.viewFolder()
		if !ok {
			return
		}
		open := api.TabOpen{Kind: state.KindFile, Space: at.space, Group: at.group, Dir: at.dir}
		if open.Path, ok = pathBelow(at.dir, p.Path); !ok {
			open.Dir, open.Path = splitPath(p.Path)
		}
		var from state.ID
		if at.away {
			from = at.asks
		}
		m.openFile(open, from, FileSpot{Line: p.Line})
	})
}

// showPath marks a file or folder that a pane names in its folder, in the files of the space if it lies there.
func (m *Model) showPath(id state.ID, p api.PanePath) {
	m.focusPane(id)
	m.client.Ordered(func() {
		at, _ := m.viewFolder()
		path, below := pathBelow(at.dir, p.Path)
		if !below {
			m.showInWindow(splitPath(p.Path))
			return
		}
		parts := strings.Split(path, "/")
		m.openView(state.KindFiles, func(a Area) {
			if a, ok := a.(MarkShower); ok {
				a.ShowDir(parts[:len(parts)-1])
				a.MarkEntry(parts[len(parts)-1])
			}
		})
	})
}

// showInWindow shows a folder of the machine that shows in the Files window, with an entry marked unless that is "".
func (m *Model) showInWindow(folder, entry string) {
	at := filesPlace{Machine: m.machine.now.ID, FilesAt: api.FilesAt{Root: folder}}
	if len(m.files.tabs) > 0 {
		m.openFiles()
		m.openFilesPlace(at)
	} else if m.insertFilesTab(at) {
		m.openFiles()
	}
	if a := m.files.front(); a != nil && entry != "" {
		if a, ok := a.Area.(MarkShower); ok {
			a.MarkEntry(entry)
		}
	}
}

// pathBelow is a path of any machine as seen from a folder above it, with slashes.
func pathBelow(folder, path string) (below string, ok bool) {
	if folder == "" {
		return "", false
	}
	same := func(a, b string) bool { return a == b }
	if !strings.HasPrefix(path, "/") { // of Windows
		folder, path, same = strings.ReplaceAll(folder, `\`, "/"), strings.ReplaceAll(path, `\`, "/"), strings.EqualFold
	}
	folder = strings.TrimRight(folder, "/") + "/"
	if len(path) <= len(folder) || !same(path[:len(folder)], folder) {
		return "", false
	}
	return path[len(folder):], true
}

// splitPath parts an absolute path of any machine into its folder and its name, which the top of a disk has not.
func splitPath(path string) (folder, name string) {
	separators := "/"
	if !strings.HasPrefix(path, "/") {
		separators = `/\`
	}
	i := strings.LastIndexAny(path, separators)
	if folder = path[:i+1]; !topOfDisk(folder) {
		folder = folder[:i]
	}
	return folder, path[i+1:]
}
