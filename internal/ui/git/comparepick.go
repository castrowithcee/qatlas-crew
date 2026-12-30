package git

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// The ways from a list to a comparison.
const (
	actionWithNow     = "compare-now"
	actionWithAnother = "compare-another"
)

// commitSide is the side of a commit of the history.
func commitSide(id string) side { return side{rev: id, label: short(id)} }

// now is the checked out commit, not the working tree.
var now = side{rev: "HEAD", label: "now"}

// compareChoices are the entries of the menu of a commit.
func (h *history) compareChoices(choice func(label, do string) ui.Choice) []ui.Choice {
	if !h.a.comparable() {
		return nil
	}
	return []ui.Choice{{}, choice("Compare with now", actionWithNow),
		choice("Compare with another...", actionWithAnother), {}}
}

// compareFrom compares the selected commit with now, or takes it as the first of two.
func (h *history) compareFrom(how string) {
	l := h.log
	if l.sel >= len(l.all) {
		return
	}
	id := l.all[l.sel].ID
	if how == actionWithAnother {
		h.picking, h.first = true, id
		return
	}
	h.picking = false
	h.a.showCompare(h.repo, rangeSpec{old: commitSide(id), new: now})
}

func (h *history) pickPrompt() string {
	if h.first == "" {
		return "Choose the first commit."
	}
	return "Choose the commit to compare with " + short(h.first) + "."
}

// pickCommit takes the selected commit, the older of the two as the old side.
func (h *history) pickCommit() {
	l := h.log
	if l.sel >= len(l.all) {
		return
	}
	id := l.all[l.sel].ID
	switch h.first {
	case "":
		h.first = id
	case id: // choose another one
	default:
		h.picking = false
		older, newer := h.first, id
		if i := slices.IndexFunc(l.all, func(c api.GitCommit) bool { return c.ID == older }); i >= 0 && i < l.sel {
			older, newer = newer, older
		}
		h.a.showCompare(h.repo, rangeSpec{old: commitSide(older), new: commitSide(newer)})
	}
}

// cancel ends the choice of commits, or goes back from the history.
func (h *history) cancel() {
	l := h.log
	switch {
	case h.picking:
		h.picking = false
	case l.path != "":
		h.press(buttonAllFiles)
	case l.from != "":
		h.press(buttonCurrent)
	default:
		h.a.turn(0)
	}
}

// canCompare reports that the selected branch can be compared with the current one.
func (b *branches) canCompare() bool {
	return b.a.comparable() && b.sel < len(b.all.Branches) && !b.all.Branches[b.sel].Current
}

// current is the checked out branch, now if there is none.
func (b *branches) current() side {
	if n, ok := b.checkedOut(); ok {
		return side{rev: localRef + n.Name, label: n.Name}
	}
	return now
}

// compare shows what the selected branch brings to the current one.
func (b *branches) compare() {
	if !b.canCompare() {
		return
	}
	n := b.all.Branches[b.sel]
	ref := localRef
	if n.Remote {
		ref = remoteRef
	}
	b.a.showCompare(b.repo, rangeSpec{old: b.current(), new: side{rev: ref + n.Name, label: n.Name}, branches: true})
}

func (b *branches) compareChoices() []ui.Choice {
	if !b.canCompare() {
		return nil
	}
	return []ui.Choice{{Label: "Compare with " + ascii(b.current().label), Msg: action{b, buttonCompare, ""}, As: "Compare"}}
}
