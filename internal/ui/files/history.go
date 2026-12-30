package files

import "github.com/castrowithcee/qatlas-crew/internal/api"

// history is where an area of the Files window has been. It is noted rather than told by each way there is to change
// the folder.
type history struct {
	shown     api.FilesAt // the folder noted last
	back, fwd []api.FilesAt
}

// visitsKept bounds how far back one goes.
const visitsKept = 100

// note takes the folder that shows now, which is one more step unless it is the one noted last.
func (a *Area) note() {
	p := a.at
	if !p.roams {
		return
	}
	h, now := &p.hist, a.Folder()
	if now.Root == "" { // the home folder is still being looked up
		return
	}
	if h.shown.Root != "" && a.fullOf(h.shown) != a.fullOf(now) {
		h.back = append(h.back, h.shown)
		h.back, h.fwd = h.back[max(len(h.back)-visitsKept, 0):], nil
	}
	h.shown = now
}

// goBack shows the folder before in the history, goForward the one after it.
func (a *Area) goBack(p *place)    { a.step(p, &p.hist.back, &p.hist.fwd) }
func (a *Area) goForward(p *place) { a.step(p, &p.hist.fwd, &p.hist.back) }

func (a *Area) step(p *place, from, to *[]api.FilesAt) {
	a.note()
	if len(*from) == 0 {
		return
	}
	at := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, p.hist.shown)
	p.hist.shown = at
	a.goTo(p, at.Root, partsOf(at.Path))
}
