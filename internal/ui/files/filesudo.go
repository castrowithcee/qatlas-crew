package files

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/texts"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// whole is the path to name the file by.
func (f *File) whole() string {
	return state.Content{Kind: state.KindFile, Dir: f.root, Path: f.path}.File()
}

// needsSudo reports that the file can only be read again with sudo, which is not open.
func (f *File) needsSudo() bool { return !f.sudoOpen() && (f.doc.denied || f.doc.sudo) }

// openWithSudo reads the file of d, which the rights of the server are not enough for.
func (f *File) openWithSudo(d *document) {
	f.host.WithSudo(ui.Unlock{
		About: "File: " + f.whole(), Verb: "Open",
		Wanted: func() bool { return f.shown && f.doc == d },
		Run:    func(fresh bool) { f.readWithSudo(d, fresh) },
		Fail: func(why string) {
			d.edit = false
			if why != "" {
				d.message = "Could not read the file: " + why + "."
			}
		},
	})
}

func (f *File) readWithSudo(d *document, fresh bool) {
	r := reading{of: d, what: "Loading", sudo: true, large: d.large, waited: true, show: d}
	f.fetchFile(direct[api.FileContent], r, func(res texts.File, err error) {
		switch {
		case f.doc != d:
			d.drop()
		case f.keepsOld(d, err):
		case !fresh && codeOf(err) == api.CodeSudoClosed:
			f.client.Sudo.Open = false
			f.openWithSudo(d)
		default:
			f.tookFile(d, res, err)
		}
	})
}

// saveWithSudo writes what the rights of the server are not enough for. The text stays if it is given up.
func (f *File) saveWithSudo(b *buffer, revision string) {
	b.say("Not saved: your rights are not enough for this file.", true)
	f.host.WithSudo(f.bufferUnlock(b, "Save", func(fresh bool) { f.put(b, revision, true, fresh) }))
}

func (f *File) bufferUnlock(b *buffer, verb string, run func(fresh bool)) ui.Unlock {
	return ui.Unlock{
		About: "File: " + f.whole(), Verb: verb, Run: run,
		Wanted: func() bool { return f.shown && f.buf == b && !b.closed },
		Fail: func(why string) {
			b.closeAfter = false
			if why != "" {
				b.say("Not saved: "+why+".", true)
			}
		},
	}
}
