package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The window for owner, group and permissions. What it does not know, or what differs between the entries, stays as it
// is until somebody chooses something else.

const (
	permWidth   = 60
	permColumn  = 8 // of the words at the left
	permSuggest = 5 // names below a field

	permOwner  = "owner"
	permGroup  = "group"
	permBit    = "bit:"
	permInside = "inside"
	permName   = "name:"
	permGo     = "apply"
	permCancel = "cancel"

	permStays = "stays as it is"
)

// PermissionsHost is the part of Host that changes permissions.
type PermissionsHost interface {
	// AskPermissions opens the window for owner, group and permissions.
	AskPermissions(p PermissionsForm)
	// Working shows how far work is, which stop ends. say puts a line in the place of the one before, and "" closes the
	// window.
	Working(title string, stop func()) (say func(line string))
	// Note says for a while what was done and cannot be taken back.
	Note(text string)
}

// PermissionsForm is what the window starts with. All of its texts may be untrusted.
type PermissionsForm struct {
	About string // the entry, or how many
	// Folders says that there is a folder among them. Then the right to run is the one to open, and what they hold can
	// go along.
	Folders bool
	Several bool
	// Owner and Group are empty where they differ.
	Owner, Group string
	// Mode are the permissions, bits of 0777, but for those in Mixed, which differ. Special are bits such as
	// api.ModeSetuid that some entry has.
	Mode, Mixed, Special uint32
	// Sudo is what the window says when the rights are not enough, "" where sudo cannot help. Foreign says that they
	// are not from the start.
	Sudo    string
	Foreign bool
	// Accounts asks for the names to suggest.
	Accounts func(done func(users, groups []string))
	// Send does the change and calls done with "" once it has begun, else with why not, which the window shows. done
	// reports whether the window was still there for it.
	Send func(c PermissionsChange, done func(problem string) bool)
}

// PermissionsChange is what was chosen. Owner and Group are empty to keep the present ones.
type PermissionsChange struct {
	Owner, Group string
	Set, Clear   uint32
	Inside       bool
}

type permissionsWindow struct {
	partsWindow
	form          PermissionsForm
	owner, group  renaming
	users, groups []string
	typed         bool // the field with the keyboard was typed into, so that names are suggested
	bits          bitChoice
	sending       submission
	lost          func() bool
}

// AskPermissions implements PermissionsHost.
func (h areaHost) AskPermissions(p PermissionsForm) {
	if h.gone() {
		return
	}
	w := &permissionsWindow{form: p, owner: field(p.Owner), group: field(p.Group), bits: bitChoice{on: p.Mode, mixed: p.Mixed}, lost: h.gone}
	w.partsWindow = partsWindow{of: w, focus: permBit + "0", main: permGo}
	h.m.show(w)
	p.Accounts(func(users, groups []string) {
		w.users, w.groups = users, groups
		h.m.dirty = true
	})
}

// Note implements PermissionsHost.
func (h areaHost) Note(text string) { h.m.showUndo(nil, clean(text, false)) }

// Working implements PermissionsHost.
func (h areaHost) Working(title string, stop func()) func(string) {
	var d *dialog
	stopped := false
	end := func(*Model) { stopped = true; stop() }
	return func(line string) {
		m := h.m
		m.dirty = true
		switch shown := d != nil && m.pop == overlay(d); {
		case line == "" && shown:
			m.closePopup()
		case line == "" || stopped || h.gone():
		case shown:
			d.lines = []string{clean(line, false)}
			m.relayout()
		case m.free():
			d = &dialog{title: title, lines: []string{clean(line, false)}, buttons: []string{"Stop"},
				tips: []string{"What is changed already stays so"}, picks: []func(*Model){end}, refused: end,
				lost: func(*Model) bool { return h.gone() }}
			m.show(d)
		}
	}
}

func (w *permissionsWindow) frame(*Model) popupWindow {
	apply := windowChoice(permGo, "Apply", "Change what was chosen", w.focus)
	apply.main = true
	cancel := windowChoice(permCancel, "Cancel", "Close without a change", w.focus)
	cancel.cancel = true
	return popupWindow{title: "Permissions", aside: clean(w.form.About, false), width: permWidth, fills: true,
		buttons: []windowButton{apply, cancel}}
}

// whose are the rows of the permissions.
var whose = []string{"Owner", "Group", "Others"}

func bitAt(i int) uint32 { return 1 << (8 - i) }

func (w *permissionsWindow) build(m *Model, width int) partBuild {
	b := partBuild{m: m, focus: w.focus, width: width}
	w.buildAccount(&b, "Owner", permOwner, &w.owner, w.form.Owner, w.users)
	w.buildAccount(&b, "Group", permGroup, &w.group, w.form.Group, w.groups)
	heads := []string{"Read", "Write", "Run"}
	if w.form.Folders {
		heads[2] = "Open"
	}
	for i, head := range heads {
		b.spanAt(permColumn*(i+1), head, look.Current().Quiet)
	}
	b.y++
	open := false
	for i := range 9 {
		if i%3 == 0 {
			b.spanAt(0, whose[i/3], look.Current().Quiet)
		}
		if _, stays := w.bits.bit(bitAt(i)); stays {
			open = true
		}
		b.button(formChip{key: permBit + strconv.Itoa(i), label: " " + w.bits.mark(bitAt(i)) + " ", style: look.Current().Accent,
			act: func() { w.bits.turn(bitAt(i)) }}, permColumn*(i%3+1), 3)
		if i%3 == 2 {
			b.y++
		}
	}
	if open {
		b.label("▣ " + permStays)
	} else {
		b.label("As a number " + w.number())
	}
	w.buildRest(&b)
	return b
}

// buildAccount is the field of the owner or group, with the names that fit what is typed below it.
func (w *permissionsWindow) buildAccount(b *partBuild, label, key string, in *renaming, was string, names []string) {
	hint := permStays
	if was == "" && !w.bits.inside {
		hint = "different, " + permStays
	}
	b.spanAt(0, label, look.Current().Quiet)
	b.input(key, in, permColumn, b.width-permColumn, fieldRows, hint)
	b.y += fieldRows
	if !w.typed || w.focus != key && !strings.HasPrefix(w.focus, permName+key) {
		return
	}
	var chips []formChip
	for _, name := range accountsLike(names, in.String()) {
		chips = append(chips, formChip{key: permName + key + ":" + name, label: " " + clean(name, false) + " ",
			style: look.Current().Button, act: func() {
				*in = field(name)
				w.typed, w.focus = false, key
			}})
	}
	if len(chips) > 0 {
		b.chips(chips)
	}
}

// accountsLike are the names with typed in them, those that begin with it first.
func accountsLike(names []string, typed string) []string {
	typed = strings.TrimSpace(typed)
	if typed == "" || slices.Contains(names, typed) {
		return nil
	}
	var first, rest []string
	for _, name := range names {
		switch {
		case strings.HasPrefix(name, typed):
			first = append(first, name)
		case strings.Contains(name, typed):
			rest = append(rest, name)
		}
	}
	all := append(first, rest...)
	return all[:min(len(all), permSuggest)]
}

func (w *permissionsWindow) buildRest(b *partBuild) {
	quiet := look.Current().Quiet
	if names := specialNames(w.form.Special); names != "" {
		b.text(names+" "+permStays+".", quiet)
	}
	if w.form.Folders {
		b.y++
		b.insideBox(w.bits.inside, w.pressInside)
		if w.bits.inside || w.form.Several {
			b.text("Open is for folders. Files keep who may run them.", quiet)
		}
	}
	b.message("", formMessage{look.LevelWarning, w.sending.problem})
}

// specialNames names the bits of mode beyond 0777.
func specialNames(mode uint32) string {
	var names []string
	for _, bit := range []struct {
		is   uint32
		name string
	}{{api.ModeSetuid, "Setuid"}, {api.ModeSetgid, "Setgid"}, {api.ModeSticky, "Sticky bit"}} {
		if mode&bit.is != 0 {
			names = append(names, bit.name)
		}
	}
	return strings.Join(names, ", ")
}

// number are the permissions as chmod takes them, with the bits beyond 0777 of a single entry.
func (w *permissionsWindow) number() string {
	mode := uint32(0)
	for i := range 9 {
		if on, _ := w.bits.bit(bitAt(i)); on {
			mode |= bitAt(i)
		}
	}
	if !w.form.Several {
		mode |= w.form.Special
	}
	return fmt.Sprintf("%03o", mode)
}

func (w *permissionsWindow) pressInside() {
	w.bits.inside = !w.bits.inside
	insideName(&w.owner, w.form.Owner, w.bits.inside)
	insideName(&w.group, w.form.Group, w.bits.inside)
}

// change is what differs from the start.
func (w *permissionsWindow) change() PermissionsChange {
	out := PermissionsChange{Inside: w.bits.inside, Owner: chosenName(&w.owner, w.form.Owner, w.bits.inside),
		Group: chosenName(&w.group, w.form.Group, w.bits.inside)}
	out.Set, out.Clear = w.bits.changes()
	return out
}

func (w *permissionsWindow) act(m *Model, key string) {
	if key == permCancel {
		w.cancel(m)
	}
	if key != permGo || w.sending.busy {
		return
	}
	c := w.change()
	if c == (PermissionsChange{Inside: c.Inside}) {
		m.closePopup()
		return
	}
	w.sending.send(m, w, func(done func(string) bool) { w.form.Send(c, done) })
}

func (w *permissionsWindow) changed(*Model) { w.typed, w.sending.problem = true, "" }

func (w *permissionsWindow) cancel(m *Model) { m.closePopup() }

// hint says before the change that sudo will be needed: a file of somebody else, or one to give away.
func (w *permissionsWindow) hint() string {
	if w.form.Foreign || w.change().Owner != "" {
		return w.form.Sudo
	}
	return ""
}

func (w *permissionsWindow) tip(key string) string {
	switch {
	case key == permOwner:
		return "The user it belongs to, by name or number"
	case key == permGroup:
		return "The group it belongs to, by name or number"
	case key == permInside:
		return "Change what the folder holds too, links are left out"
	case strings.HasPrefix(key, permName):
		return "Take this name"
	}
	i, _ := strconv.Atoi(strings.TrimPrefix(key, permBit))
	who := []string{"the owner", "the group", "everyone else"}[i/3]
	what := []string{"read", "write", "run"}[i%3]
	if i%3 == 2 && w.form.Folders {
		what = "open"
	}
	return "Whether " + who + " may " + what + " it"
}

// key lets up and down go from row to row of the permissions.
func (w *permissionsWindow) key(m *Model, k tea.Key) {
	if at, ok := strings.CutPrefix(w.focus, permBit); ok {
		i, _ := strconv.Atoi(at)
		switch {
		case (k.Code == tea.KeyUp || k.Code == tea.KeyKpUp) && i >= 3:
			i -= 3
		case (k.Code == tea.KeyDown || k.Code == tea.KeyKpDown) && i < 6:
			i += 3
		default:
			i = -1
		}
		if i >= 0 {
			w.focus, w.moved = permBit+strconv.Itoa(i), true
			m.relayout()
			return
		}
	}
	before := w.focus
	w.partsWindow.key(m, k)
	if w.focus != before && !strings.HasPrefix(w.focus, permName) {
		w.typed = false
	}
}

func (w *permissionsWindow) gone(*Model) bool { return w.lost() }
