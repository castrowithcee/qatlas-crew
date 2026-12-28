package ui

import (
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

// An open list of snippets follows what other programs and the transfer change
// in the folder.
const watchEvery = 2 * time.Second

type (
	// lookedMsg is what a look into the folder found, with book if it changed.
	lookedMsg struct {
		window *snippetWindow
		stamp  string
		book   *snippetBook
	}
	// lookDueMsg ends the wait for the next look.
	lookDueMsg struct{ window *snippetWindow }
)

// followSnippetList starts to look when the list shows and stops when it no
// longer does, as below a form or a dialog.
func (m *Model) followSnippetList() {
	w := m.snippetList
	switch {
	case w == nil || m.pop != w.searchList:
		m.watched = nil
	case m.watched != w:
		m.watched = w
		m.later = append(m.later, m.lookAtSnippets(w, false))
	}
}

// lookAtSnippets reads the folder again outside of the input if it changed
// since the last look, or anyway with force.
func (m *Model) lookAtSnippets(w *snippetWindow, force bool) tea.Cmd {
	dir, seen := m.side.SnippetsDir, w.seen
	next := snippetBook{pane: w.book.pane, program: w.book.program, system: w.book.system}
	return func() tea.Msg {
		out := lookedMsg{window: w, stamp: folderStamp(dir)}
		if dir == "" || !force && (seen == "" || seen == out.stamp) {
			return out
		}
		book := next
		book.sources, book.writes = map[string]*snippets.Source{}, map[string]bool{}
		book.err = book.read(dir)
		for name := range book.sources {
			book.canWrite(name) // asked here, so that drawing does not have to
		}
		out.book = &book
		return out
	}
}

func (l lookedMsg) fire(m *Model) {
	w := l.window
	w.seen = l.stamp
	if m.watched != w {
		return
	}
	if l.book != nil {
		w.take(m, *l.book)
	}
	m.later = append(m.later, m.after(watchEvery, func(time.Time) tea.Msg { return lookDueMsg{w} }))
}

func (d lookDueMsg) fire(m *Model) {
	if m.watched == d.window {
		m.later = append(m.later, m.lookAtSnippets(d.window, false))
	}
}

// take shows another book and keeps the search, the filters and the choice.
func (w *snippetWindow) take(m *Model, book snippetBook) {
	source := w.sources[w.only]
	w.book, w.away = book, book.away() > 0
	w.sources, w.filters, w.only = []string{""}, nil, 0
	w.chooseSource(m)
	w.only = max(slices.Index(w.sources, source), 0)
	w.buttons = nil
	w.addButtons(m)
	m.relayout()
}

// folderStamp changes with every file of the sources of snippets and with the
// single file beside them.
func folderStamp(dir string) string {
	h := fnv.New64a()
	add := func(path string, info fs.FileInfo) {
		_, _ = io.WriteString(h, path+"\x00"+strconv.FormatInt(info.Size(), 10)+"\x00"+
			strconv.FormatInt(info.ModTime().UnixNano(), 10)+"\n")
	}
	local := filepath.Join(dir, "local")
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir() && (path == local || d.Name() == ".git" || d.Name() == snippets.WorkFolder):
			return filepath.SkipDir
		case !d.IsDir():
			if info, err := d.Info(); err == nil {
				add(path, info)
			}
		}
		return nil
	})
	if info, err := os.Stat(filepath.Join(filepath.Dir(dir), "snippets.yaml")); err == nil {
		add("snippets.yaml", info)
	}
	return strconv.FormatUint(h.Sum64(), 16)
}
