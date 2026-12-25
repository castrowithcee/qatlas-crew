package ui

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// maxPickRead and maxPickShown bound what a huge folder costs.
	maxPickRead  = 10000
	maxPickShown = 500
)

// pathPick finds a path of the machine qcrew runs on: one types it, with completion, or goes through the folders.
type pathPick struct {
	list    *searchList
	folders bool     // only those
	read    string   // the folder part of the input whose entries these are
	all     []string // sorted, folders end with a slash
}

// split parts the input into the folder, as typed, and the begun name.
func (p *pathPick) split() (dir, name string) {
	text := p.list.input.String()
	at := strings.LastIndexFunc(text, func(r rune) bool { return r < utf8.RuneSelf && os.IsPathSeparator(byte(r)) })
	return text[:at+1], text[at+1:]
}

// expandHome is the folder the typed one stands for, "" if it is not absolute.
func expandHome(dir string) string {
	if len(dir) > 1 && dir[0] == '~' && os.IsPathSeparator(dir[1]) {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, dir[2:])
		}
	}
	if !filepath.IsAbs(dir) {
		return ""
	}
	return filepath.Clean(dir)
}

// matches are the entries of the typed folder that begin like the typed name.
func (p *pathPick) matches() []string {
	dir, name := p.split()
	if dir != p.read {
		p.read, p.all = dir, listFolder(expandHome(dir))
		if p.folders {
			p.all = slices.DeleteFunc(p.all, func(e string) bool { return !strings.HasSuffix(e, "/") })
		}
	}
	var out []string
	for _, e := range p.all {
		if strings.HasPrefix(e, name) {
			out = append(out, e)
		}
	}
	return out
}

// listFolder leaves out what cannot be shown, and what is no folder or file. Hidden entries come last.
func listFolder(dir string) []string {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer f.Close()
	entries, _ := f.ReadDir(maxPickRead) // what was read until an error counts
	var out []string
	for _, e := range entries {
		mode := e.Type()
		if mode&os.ModeSymlink != 0 {
			info, err := os.Stat(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			mode = info.Mode().Type()
		}
		switch {
		case !utf8.ValidString(e.Name()) || strings.ContainsFunc(e.Name(), harmful):
		case mode.IsDir():
			out = append(out, e.Name()+"/")
		case mode.IsRegular():
			out = append(out, e.Name())
		}
	}
	hidden := func(name string) int {
		if name[0] == '.' {
			return 1
		}
		return 0
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(hidden(a)-hidden(b), strings.Compare(a, b)) })
	return out
}

// rows are those of the matches, each after the sign it gets.
func (p *pathPick) rows(sign func(entry string) string) []listRow {
	found := p.matches()
	if len(found) == 0 {
		none := " Nothing there of that name."
		if _, name := p.split(); p.folders && name == "" {
			none = " No folders in here."
		}
		return []listRow{{spans: []span{{none, look.Current().Quiet}}}}
	}
	var out []listRow
	for _, e := range found[:min(len(found), maxPickShown)] {
		style := uv.Style{}
		if strings.HasSuffix(e, "/") {
			style = look.Current().Accent
		}
		out = append(out, listRow{id: e, spans: []span{{" " + sign(e) + e, style}}})
	}
	if more := len(found) - maxPickShown; more > 0 {
		out = append(out, listRow{spans: []span{{" " + strconv.Itoa(more) + " more, type further.", look.Current().Quiet}}})
	}
	return out
}

func (p *pathPick) set(m *Model, text string) {
	p.list.input = newRenaming(text)
	p.list.restart()
	m.relayout()
}

// complete goes as far as all matches begin alike.
func (p *pathPick) complete(m *Model) {
	found := p.matches()
	if len(found) == 0 {
		return
	}
	dir, name := p.split()
	common := found[0]
	for _, e := range found[1:] {
		for !strings.HasPrefix(e, common) {
			_, size := utf8.DecodeLastRuneInString(common)
			common = common[:len(common)-size]
		}
	}
	if len(common) > len(name) {
		p.set(m, dir+common)
	}
}
