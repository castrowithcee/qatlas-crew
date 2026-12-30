package files

import (
	"cmp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// doUseSudo is the ID of the button that reads a folder with sudo.
const doUseSudo = "usesudo"

// closed are the folders that show and that only sudo can read now.
func (a *Area) closed(p *place) []*listing {
	return slices.DeleteFunc(p.shows(), func(l *listing) bool {
		return !(l.failed != "" && l.denied || l.sudo && !a.sudoOpen())
	})
}

func (a *Area) closedButton(p *place, out []look.Action) []look.Action {
	if len(out) > 0 && len(a.closed(p)) > 0 {
		out = append([]look.Action{{ID: doUseSudo, Label: "Use sudo"}}, out...)
	}
	return out
}

// listWithSudo reads a folder that the rights of the server are not enough for: the marked one, or else the first.
func (a *Area) listWithSudo(p *place) {
	all := a.closed(p)
	if len(all) == 0 {
		return
	}
	l := all[0]
	if p.browsing() {
		t := p.marked()
		if i := slices.IndexFunc(all, func(l *listing) bool { return slices.Equal(l.dir, t.dir) || t.holds(keyOf(l.dir)) }); i >= 0 {
			l = all[i]
		}
	}
	l.seq++ // an answer still under way counts no more
	seq := l.seq
	about := "The folder of the space"
	if root := cmp.Or(p.root, p.outside); root != "" {
		about = "Folder: " + under(root, keyOf(l.dir))
	}
	a.host.WithSudo(ui.Unlock{
		About: about, Verb: "Open",
		Wanted: func() bool { return a.shown && p.awaits(&fetch{list: l, seq: seq}) },
		Run: func(fresh bool) {
			a.get(p, &fetch{list: l, seq: seq, known: l.revision, sudo: true, asked: true, fresh: fresh})
		},
		Fail: func(why string) {
			if why != "" {
				a.tell(p, "Could not read the folder: "+why+".")
			}
		},
	})
}

// sudoClosed takes that there was no sudo for f and reports whether that was so. What shows stays, and only for what
// the user has asked for there is a question.
func (a *Area) sudoClosed(p *place, f *fetch, err error) bool {
	if !f.sudo || codeOf(err) != api.CodeSudoClosed {
		return false
	}
	a.client.Sudo.Open = false
	switch {
	case !f.asked:
	case f.fresh || f.offset > 0:
		a.tell(p, "Could not read the folder: "+reason(err)+".")
	default:
		a.listWithSudo(p)
	}
	return true
}

// under is the whole path of an entry of root.
func under(root, path string) string {
	if path == "" {
		return root
	}
	return strings.TrimSuffix(root, "/") + "/" + path
}
