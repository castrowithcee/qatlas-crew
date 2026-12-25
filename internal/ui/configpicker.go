package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// maxPickRead and maxPickShown bound what a huge folder costs.
	maxPickRead  = 10000
	maxPickShown = 500
)

// configPick is the picker of another ssh config file. It looks at the files of
// this machine, where ssh runs.
type configPick struct {
	list *searchList
	read string   // the folder part of the input whose entries these are
	all  []string // sorted, folders end with a slash
}

// configPicker asks for another file whose names can be picked. back is the
// window it was opened from, under what lies below that.
func (m *Model) configPicker(under, back overlay) *searchList {
	setup := &m.machine.setup
	dir := setup.configDir
	if dir == "" && m.side.Setup.SSHConfig != "" {
		dir = filepath.Dir(m.side.Setup.SSHConfig)
	}
	start := shortPath(dir)
	if start == "" || !os.IsPathSeparator(start[len(start)-1]) {
		start += "/"
	}
	p := &configPick{}
	p.list = &searchList{title: "Use another ssh config", hint: "Path of the file", width: addWidth, height: addHeight,
		under: back, input: newRenaming(start), complete: p.complete,
		below: []string{"Type a path, tab completes it. Files it includes count too."},
		rows:  func(*Model, []string, int, int) []listRow { return p.rows() }}
	p.list.buttons = []listButton{
		{key: "enter", main: true, run: func(m *Model, _ *searchList, name string) { p.choose(m, under, name) }},
		{label: "Cancel", run: func(m *Model, s *searchList, _ string) { s.close(m) }},
	}
	if setup.config != "" {
		p.list.buttons = append(p.list.buttons, listButton{label: "Use ~/.ssh/config", run: func(m *Model, _ *searchList, _ string) {
			m.machine.setup.config = ""
			m.addMachine(under)
		}})
	}
	return p.list
}

// split parts the input into the folder, as typed, and the begun name.
func (p *configPick) split() (dir, name string) {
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
func (p *configPick) matches() []string {
	dir, name := p.split()
	if dir != p.read {
		p.read, p.all = dir, listConfigDir(expandHome(dir))
	}
	var out []string
	for _, e := range p.all {
		if strings.HasPrefix(e, name) {
			out = append(out, e)
		}
	}
	return out
}

// listConfigDir leaves out what cannot be shown, and what is no folder or file.
func listConfigDir(dir string) []string {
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
	slices.Sort(out)
	return out
}

func (p *configPick) rows() []listRow {
	found := p.matches()
	if len(found) == 0 {
		return []listRow{{spans: []span{{" Nothing there of that name.", look.Current().Quiet}}}}
	}
	var out []listRow
	for _, e := range found[:min(len(found), maxPickShown)] {
		style := uv.Style{}
		if strings.HasSuffix(e, "/") {
			style = look.Current().Accent
		}
		out = append(out, listRow{id: e, spans: []span{{" " + e, style}}})
	}
	if more := len(found) - maxPickShown; more > 0 {
		out = append(out, listRow{spans: []span{{" " + strconv.Itoa(more) + " more, type further.", look.Current().Quiet}}})
	}
	return out
}

func (p *configPick) set(m *Model, text string) {
	p.list.input = newRenaming(text)
	p.list.restart()
	m.relayout()
}

// complete goes as far as all matches begin alike.
func (p *configPick) complete(m *Model) {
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

// choose opens a folder or takes a file.
func (p *configPick) choose(m *Model, under overlay, name string) {
	dir, _ := p.split()
	full := expandHome(dir)
	switch {
	case name == "" || full == "":
	case strings.HasSuffix(name, "/"):
		p.set(m, dir+name)
	default:
		path, err := remote.OwnSSHConfig(filepath.Join(full, name))
		if err != nil {
			m.informOver(under, "Use another ssh config", err.Error())
			return
		}
		m.machine.setup.config, m.machine.setup.configDir = path, full
		m.addMachine(under)
	}
}
