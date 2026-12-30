package ui

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	sshProgramKey = "ssh_program"
	sshFromPath   = "PATH" // the row for no choice, which no path can be
)

// findPrograms is a test seam.
var findPrograms = remote.FindPrograms

// sshPick is the window that chooses the ssh of this machine. It lists the installed ones until a path is typed.
type sshPick struct {
	pathPick
	page      *settingsPage
	found     []remote.Program
	searching bool
}

// programsFound is the end of the search, which runs beside the user interface.
type programsFound struct {
	pick  *sshPick
	found []remote.Program
}

func (f programsFound) fire(m *Model) {
	f.pick.found, f.pick.searching = f.found, false
	m.relayout()
}

func sshProgramControl(now any) settingsControl {
	label, _ := now.(string)
	if label == "" {
		label = "from PATH"
	}
	return settingsControl{label: clean(label, false), kind: valueControl,
		run: func(m *Model, p *settingsPage) { m.openSSHPick(p) }}
}

func (m *Model) openSSHPick(page *settingsPage) {
	p := &sshPick{page: page, searching: true}
	p.list = &searchList{title: "Choose ssh", hint: "Type the path of another one", width: addWidth, height: addHeight,
		under: page, input: newRenaming(""), complete: p.complete, opens: true,
		below: []string{"Type a path for another program, tab completes it."},
		rows:  p.view}
	p.list.buttons = []listButton{
		{key: "enter", main: true, run: func(m *Model, _ *searchList, name string) { p.choose(m, name) }},
		{label: "Cancel", free: true, run: func(m *Model, s *searchList, _ string) { s.close(m) }},
	}
	m.later = append(m.later, func() tea.Msg { return programsFound{p, findPrograms(context.Background())} })
	m.show(p.list)
}

func (p *sshPick) view(m *Model, _ []string, _, width int) []listRow {
	if p.list.input.String() != "" {
		return p.rows(func(string) string { return "" })
	}
	now, _ := p.page.file.Value(sshProgramKey).(string)
	var out []listRow
	add := func(id, name string, more ...string) {
		mark := "  "
		if id == now || id == sshFromPath && now == "" {
			mark = "● "
		}
		for i, line := range wrapped(m, clean(name, false), max(width-3, 1)) {
			out = append(out, listRow{id: id, tail: i > 0, spans: []span{{" " + mark + line, uv.Style{}}}})
			mark = "  "
		}
		for _, text := range more {
			for _, line := range wrapped(m, clean(text, false), max(width-5, 1)) {
				out = append(out, listRow{id: id, tail: true, spans: []span{{"     " + line, look.Current().Quiet}}})
			}
		}
	}
	add(sshFromPath, "ssh from PATH", "What your system starts as ssh")
	if now != "" && !p.searching && !slices.ContainsFunc(p.found, func(f remote.Program) bool { return f.Path == now }) {
		add(now, now, "Your own path")
	}
	for _, f := range p.found {
		more := []string{f.Version}
		if f.Note != "" {
			more = append(more, f.Note)
		}
		add(f.Path, f.Path, more...)
	}
	if p.searching {
		out = append(out, listRow{spans: []span{{" Looking for installed programs…", look.Current().Quiet}}})
	}
	return out
}

// choose takes a program of the list or of the typed folder, or opens a folder.
func (p *sshPick) choose(m *Model, name string) {
	path := name
	if p.list.input.String() != "" {
		dir, _ := p.split()
		full := expandHome(dir)
		switch {
		case name == "" || full == "":
			return
		case strings.HasSuffix(name, "/"):
			p.set(m, dir+name)
			return
		}
		path = filepath.Join(full, name)
	}
	switch path {
	case "":
		return
	case sshFromPath:
		path = ""
	default:
		if err := remote.CheckProgram(path); err != nil {
			m.informOver(p.list, "Choose ssh", err.Error())
			return
		}
	}
	p.list.close(m)
	m.saveSetting(p.page, sshProgramKey, path)
}
