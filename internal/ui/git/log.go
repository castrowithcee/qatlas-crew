package git

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const (
	// commitsPage is how many commits are asked for at once.
	commitsPage = 100
	// overlap is how many commits in a row have to be known again for the rest
	// of the list to be taken as unchanged.
	overlap = 20
)

// commits is one history that is read page by page: of the checked out commit or
// of a branch, of all files or of one.
type commits struct {
	from, label, path string // from and its name are empty for the checked out commit

	all    []api.GitCommit
	more   bool // older ones follow
	loaded bool
	err    string
	sel    int // index in all
	list   scroll

	asking  bool   // whether the history has changed is asked for right now
	stamped bool   // that has been answered
	stamp   string // the checked out commit, or the revision of the branches
	rev     string // of the last status

	loading   bool // a page is asked for right now
	broken    bool // the last one failed: wait for the next refresh
	stale     bool // read again from the top
	reloading bool
	fresh     []api.GitCommit // read again so far
}

// check asks whether the history has changed, and reads on.
func (h *history) check(l *commits) {
	l.broken = false
	if l.asking {
		return
	}
	l.asking = true
	done := func(stamp string, err error) {
		l.asking = false
		if !h.a.live(h.at, h) || l != h.log {
			return
		}
		if err != nil {
			l.err, l.broken = reason(err), true
			return
		}
		if l.loaded {
			l.err = ""
		}
		if !l.stamped || stamp != l.stamp {
			l.stale = true
		}
		l.stamped, l.stamp = true, stamp
		h.pump()
	}
	if l.from == "" {
		req := api.GitStatusRead{GitAt: h.gitAt(), Revision: l.rev}
		ask(h.a, api.MethodGitStatus, req, func(res api.GitStatus, err error) {
			stamp := l.stamp
			if err == nil && !res.Unchanged && h.a.live(h.at, h) && l == h.log {
				stamp, l.rev = res.Commit, res.Revision
			}
			done(stamp, err)
		})
		return
	}
	ask(h.a, api.MethodGitBranches, api.GitBranchesRead{GitAt: h.gitAt(), Revision: l.stamp},
		func(res api.GitBranches, err error) { done(res.Revision, err) })
}

// pump asks for the page that is needed next, if any and if none is under way.
func (h *history) pump() {
	l := h.log
	if !l.stamped || l.loading || l.broken {
		return
	}
	if l.stale {
		l.stale, l.reloading, l.fresh = false, true, nil
	}
	req := api.GitLogRead{GitAt: h.gitAt(), From: l.from, Path: l.path, Limit: commitsPage}
	switch {
	case l.reloading:
		req.Skip = len(l.fresh)
	case l.more && max(l.sel, l.list.top+l.list.rows)+max(l.list.rows, commitsPage/5) >= len(l.all):
		// The last commit comes again, which shows that the list still fits.
		req.Skip, req.Limit = len(l.all)-1, commitsPage+1
	default:
		return
	}
	l.loading = true
	ask(h.a, api.MethodGitLog, req, func(res api.GitHistory, err error) {
		l.loading = false
		if !h.a.live(h.at, h) || l != h.log {
			return
		}
		switch {
		case err != nil:
			l.err, l.broken = reason(err), true
			return
		case l.stale: // changed while the page came
		case l.reloading:
			l.reread(res)
		default:
			l.append(res)
		}
		h.pump()
	})
}

func (l *commits) append(res api.GitHistory) {
	l.err = ""
	if len(res.Commits) == 0 || res.Commits[0].ID != l.all[len(l.all)-1].ID {
		l.stale = true
		return
	}
	l.all = append(l.all, res.Commits[1:]...)
	l.more = res.Next > 0
}

// reread takes a page of the history read again. It ends where the new pages
// meet what is known, so that not all of a long list is read anew.
//
// shortcut: commits a merge sorts below that place show only once the history
// is opened again; reading all loaded pages anew would fix it.
func (l *commits) reread(res api.GitHistory) {
	l.fresh = append(l.fresh, res.Commits...)
	switch k := l.meets(); {
	case res.Next == 0 || len(res.Commits) == 0:
		l.swap(l.fresh, false)
	case !l.loaded:
		l.swap(l.fresh, true)
	case k >= 0:
		l.swap(append(l.fresh, l.all[k:]...), l.more)
	case len(l.fresh) > len(l.all)+commitsPage:
		l.swap(l.fresh, true)
	}
}

// meets returns where the known list goes on behind the fresh one, -1 if they
// do not meet.
func (l *commits) meets() int {
	n := min(overlap, len(l.fresh), len(l.all))
	if n == 0 {
		return -1
	}
	tail := l.fresh[len(l.fresh)-n:]
	k := slices.IndexFunc(l.all, func(c api.GitCommit) bool { return c.ID == tail[0].ID })
	if k < 0 {
		return -1
	}
	for i := range min(n, len(l.all)-k) {
		if l.all[k+i].ID != tail[i].ID {
			return -1
		}
	}
	return min(k+n, len(l.all))
}

// swap shows another list. The selection stays on its commit and on the same
// line of the screen, or near where it was. A list at its top stays there, so
// that new commits show.
func (l *commits) swap(all []api.GitCommit, more bool) {
	offset, id, atTop := l.sel-l.list.top, "", l.list.top == 0
	if l.sel < len(l.all) {
		id = l.all[l.sel].ID
	}
	l.all, l.more, l.loaded, l.err = all, more, true, ""
	l.reloading, l.fresh = false, nil
	if i := slices.IndexFunc(all, func(c api.GitCommit) bool { return c.ID == id }); i >= 0 {
		l.sel = i
	}
	l.sel = max(min(l.sel, len(all)-1), 0)
	l.list.total = len(all)
	if atTop {
		l.list.reveal(l.sel)
		return
	}
	l.list.top = l.sel - offset
	l.list.clamp()
}
