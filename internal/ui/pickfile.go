package ui

import (
	"encoding/json"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// maxPickFiles bounds what a server can make this client keep of a folder.
const maxPickFiles = 50_000

// The picker that looks for a file to compare with lists the files of the folder too.

// sends reports that the picker is for sending.
func (s *sending) sends() bool { return s != nil && s.with == nil }

func (p *picker) seeksFile() bool { return p.send != nil && p.send.file != "" }

// pickFiles reads the files of the shown folder, in its parts, and marks the one with the name that is looked for.
func (m *Model) pickFiles(v *machineView, asked, offset int) {
	p := m.picker
	ask := api.FilesList{FilesAt: api.FilesAt{Root: p.dirs.Path}, Offset: offset}
	v.c.Call(api.MethodFilesList, ask, func(raw json.RawMessage, err error) {
		if m.picker != p || p.asked != asked {
			return
		}
		var res api.FileList
		if err == nil {
			err = json.Unmarshal(raw, &res)
		}
		if err != nil {
			p.waiting, p.problem = false, reasonOf(err)
			return
		}
		p.files = append(p.files, slices.DeleteFunc(res.Entries, func(e api.FileEntry) bool { return e.Kind == api.FileKindDir })...)
		if res.Next > offset && len(res.Entries) > 0 {
			if len(p.files) >= maxPickFiles {
				p.waiting, p.problem = false, "the folder holds too many files"
				return
			}
			m.pickFiles(v, asked, res.Next)
			return
		}
		p.waiting = false
		if i := slices.IndexFunc(p.rows(), func(r pickRow) bool { return r.kind == pickFile && r.path == p.send.file }); i >= 0 {
			m.selectRow(i)
		}
	})
}

func (m *Model) pickedFile(name string) {
	s, machine, dir := m.picker.send, m.picker.machine, m.picker.dirs.Path
	m.closePicker()
	s.with(m, machine, api.FilesAt{Root: dir, Path: name})
}
