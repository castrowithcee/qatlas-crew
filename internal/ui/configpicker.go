package ui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

// configPick is the picker of another ssh config file. It looks at the files of
// this machine, where ssh runs.
type configPick struct{ pathPick }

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
		under: back, input: newRenaming(start), complete: p.complete, opens: true,
		below: []string{"Type a path, tab completes it. Files it includes count too."},
		rows:  func(*Model, []string, int, int) []listRow { return p.rows(func(string) string { return "" }) }}
	p.list.buttons = []listButton{
		{key: "enter", main: true, run: func(m *Model, _ *searchList, name string) { p.choose(m, under, name) }},
		{label: "Cancel", free: true, run: func(m *Model, s *searchList, _ string) { s.close(m) }},
	}
	if setup.config != "" {
		p.list.buttons = append(p.list.buttons, listButton{label: "Use ~/.ssh/config", free: true, run: func(m *Model, _ *searchList, _ string) {
			m.machine.setup.config = ""
			m.addMachine(under)
		}})
	}
	return p.list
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
