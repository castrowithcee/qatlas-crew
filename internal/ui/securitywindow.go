package ui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The window for owner, attributes and access list of entries on Windows. What comes from the folder above shows, but
// changes only there.

const (
	secWidth  = 66
	secColumn = 12 // of the owner and the attributes
	secName   = 7  // columns of an entry of the list, the others counted from the right
	secLevel  = 23
	secOrigin = 13
	secCross  = 3

	secSwitch = "switch:"
	secDeny   = "deny:"
	secRights = "level:"
	secRemove = "remove:"
	secWho    = "who"
	secAdd    = "add"
)

// The switches of a SecurityForm.
const (
	SecurityReadOnly uint32 = 1 << iota
	SecurityHidden
	SecuritySystem
	SecurityInherits // from the folder above
)

// SecurityHost is the part of Host that changes permissions on Windows.
type SecurityHost interface {
	// AskSecurity opens the window for owner, attributes and access list.
	AskSecurity(p SecurityForm)
}

// SecurityForm is what the window starts with. All of its texts may be untrusted.
type SecurityForm struct {
	About   string // the entry, or how many
	Folders bool   // there is a folder among them, and what it holds can go along
	Owner   string // empty where it differs
	// On are the switches, but for those in Mixed, which differ.
	On, Mixed uint32
	// Access are the entries of the access list, or with Differ those that all have.
	Access []api.AccessEntry
	Differ bool
	Open   bool // there is no list
	// Accounts asks for the names to suggest.
	Accounts func(done func(users, groups []string))
	// Send does the change and calls done with "" once it has begun, else with why not, which the window shows. done
	// reports whether the window was still there for it.
	Send func(c SecurityChange, done func(problem string) bool)
}

// SecurityChange is what was chosen. Owner is empty to keep the present one.
type SecurityChange struct {
	Owner   string
	On, Off uint32
	Remove  [][]byte // AccessEntry.Raw
	Add     []api.AccessNew
	Inside  bool
}

func (c SecurityChange) empty() bool {
	return c.Owner == "" && c.On|c.Off == 0 && len(c.Remove)+len(c.Add) == 0
}

// accessRow is an entry of the list as it is to be. was is empty for a new one.
type accessRow struct {
	was    api.AccessEntry
	fresh  bool
	who    string
	deny   bool
	level  string
	remove bool
}

type securityWindow struct {
	partsWindow
	form       SecurityForm
	owner, who renaming
	bits       bitChoice
	accounts   accountList
	all        []string // the users and groups, as both can own and be in the list
	rows       []accessRow
	sending    submission
	lost       func() bool
}

// AskSecurity implements SecurityHost.
func (h areaHost) AskSecurity(p SecurityForm) {
	if h.gone() {
		return
	}
	w := &securityWindow{form: p, owner: field(p.Owner), who: field(""), bits: bitChoice{on: p.On, mixed: p.Mixed}, lost: h.gone}
	for _, inherited := range []bool{false, true} {
		for _, e := range p.Access {
			if e.Inherited == inherited {
				w.rows = append(w.rows, accessRow{was: e, who: e.Account, deny: e.Deny, level: e.Level})
			}
		}
	}
	w.partsWindow = partsWindow{of: w, focus: permOwner, main: permGo}
	h.m.show(w)
	p.Accounts(func(users, groups []string) {
		w.all = slices.Concat(users, groups)
		slices.Sort(w.all)
		w.all = slices.Compact(w.all)
		h.m.dirty = true
		h.m.relayout()
	})
}

func (w *securityWindow) frame(*Model) popupWindow {
	apply := windowChoice(permGo, "Apply", "Change what was chosen", w.focus)
	apply.main = true
	cancel := windowChoice(permCancel, "Cancel", "Close without a change", w.focus)
	cancel.cancel = true
	return popupWindow{title: "Permissions", aside: clean(w.form.About, false), width: secWidth, fills: true,
		buttons: []windowButton{apply, cancel}}
}

func (w *securityWindow) build(m *Model, width int) partBuild {
	quiet := look.Current().Quiet
	b := partBuild{m: m, focus: w.focus, width: width}
	b.spanAt(0, "Owner", quiet)
	hint := permStays
	if w.form.Owner == "" && !w.bits.inside {
		hint = "different, " + permStays
	}
	b.input(permOwner, &w.owner, secColumn, width-secColumn, fieldRows, hint)
	b.y += fieldRows
	w.accounts.build(&b, &w.partsWindow, permOwner, &w.owner, w.all)
	w.buildAttributes(&b)
	b.y++
	b.label("Access")
	w.buildList(&b)
	const add = " Add "
	b.input(secWho, &w.who, 0, width-len(add)-1, fieldRows, "User or group")
	b.button(formChip{key: secAdd, label: add, style: look.Current().Button, act: w.add}, width-len(add), len(add))
	b.y += fieldRows
	w.accounts.build(&b, &w.partsWindow, secWho, &w.who, w.all)
	b.box(w.switchKey(SecurityInherits), w.bits.mark(SecurityInherits), "Inherit from the folder above", func() { w.bits.turn(SecurityInherits) })
	if w.cut() {
		b.text("What came from there stays, as entries of its own.", quiet)
	}
	if w.form.Folders {
		b.insideBox(w.bits.inside, func() {
			w.bits.inside = !w.bits.inside
			insideName(&w.owner, w.form.Owner, w.bits.inside)
		})
	}
	if slices.ContainsFunc([]uint32{SecurityReadOnly, SecurityHidden, SecuritySystem, SecurityInherits}, func(bit uint32) bool {
		_, stays := w.bits.bit(bit)
		return stays
	}) {
		b.label("▣ " + permStays)
	}
	b.message("", formMessage{look.LevelWarning, w.sending.problem})
	return b
}

// cut reports that the entries are to take nothing over from the folder any more.
func (w *securityWindow) cut() bool {
	on, stays := w.bits.bit(SecurityInherits)
	return !on && !stays && (w.form.On|w.form.Mixed)&SecurityInherits != 0
}

func (w *securityWindow) switchKey(bit uint32) string { return secSwitch + strconv.Itoa(int(bit)) }

func (w *securityWindow) buildAttributes(b *partBuild) {
	b.spanAt(0, "Attributes", look.Current().Quiet)
	var chips []formChip
	var widths []int
	for i, name := range []string{"Read-only", "Hidden", "System"} {
		bit := SecurityReadOnly << i
		label := " " + w.bits.mark(bit) + " " + name + " "
		chips = append(chips, formChip{key: w.switchKey(bit), label: label, style: look.Current().Button, act: func() { w.bits.turn(bit) }})
		widths = append(widths, b.m.method.StringWidth(label))
	}
	at, rows := flow(widths, secColumn, b.y, b.width-secColumn, 1)
	top := b.y
	for i, chip := range chips {
		b.y = at[i].Y
		b.button(chip, at[i].X, at[i].Width)
	}
	b.y = top + rows
}

func (w *securityWindow) buildList(b *partBuild) {
	shown := false
	for i := range w.rows {
		if !w.rows[i].remove {
			w.buildEntry(b, i)
			shown = true
		}
	}
	inherits, _ := w.bits.bit(SecurityInherits)
	switch {
	case w.form.Differ:
		b.text("▣ The lists differ. Above is what all of them have, the rest "+permStays+".", look.Current().Quiet)
	case w.form.Open && !shown:
		b.message("", formMessage{look.LevelWarning, "There is no list, so everybody may do everything."})
	case w.form.Open:
		b.text("There was no list, so Everyone gets an entry with full access too.", look.Current().Quiet)
	case !shown && (!inherits || w.form.On&SecurityInherits != 0):
		b.message("", formMessage{look.LevelWarning, "The list is empty, so nobody has access."})
	}
}

// levels are what an entry can have, in the order a click goes through them.
var levels = []string{api.AccessRead, api.AccessModify, api.AccessFull}

var levelLabels = map[string]string{api.AccessRead: "Read", api.AccessModify: "Modify", api.AccessFull: "Full", api.AccessSpecial: "Special"}

func (w *securityWindow) buildEntry(b *partBuild, i int) {
	row, quiet := &w.rows[i], look.Current().Quiet
	verb, style := "allow", look.LevelSuccess.Style()
	if row.deny {
		verb, style = "deny", look.LevelCritical.Style()
	}
	fixed := row.was.Inherited || row.was.Fixed
	if at := strconv.Itoa(i); fixed || row.level == api.AccessSpecial {
		b.spanAt(0, verb, quiet)
	} else {
		b.button(formChip{key: secDeny + at, label: verb, style: style, act: func() { row.deny = !row.deny }}, 0, len(verb))
	}
	b.spanAt(secName, b.m.accountIn(row.who, b.width-secLevel-secName-1), look.Current().Ground)
	if fixed {
		b.spanAt(b.width-secLevel, levelLabels[row.level], quiet)
	} else {
		label := levelLabels[row.level] + " ▾"
		b.button(formChip{key: secRights + strconv.Itoa(i), label: label, style: look.Current().Button, act: row.next},
			b.width-secLevel, b.m.method.StringWidth(label))
	}
	if row.was.Inherited {
		origin := "inherited"
		if w.cut() {
			origin = "kept"
		}
		b.spanAt(b.width-secOrigin, origin, quiet)
	} else {
		b.button(formChip{key: secRemove + strconv.Itoa(i), label: " × ", style: look.Current().Button,
			act: func() { row.remove, w.focus = true, secWho }}, b.width-secCross, secCross)
	}
	b.y++
	if text := scopeText(row.was); w.form.Folders && !row.fresh && text != "" {
		b.spanAt(secName, b.m.method.Truncate(text, max(b.width-secName, 1), "…"), quiet)
		b.y++
	}
}

// next goes to the level after the present one. The first one of an entry is among them.
func (r *accessRow) next() {
	all := levels
	if r.was.Level == api.AccessSpecial {
		all = append([]string{api.AccessSpecial}, levels...)
	}
	r.level = all[(slices.Index(all, r.level)+1)%len(all)]
	if r.level == api.AccessSpecial {
		r.deny = r.was.Deny
	}
}

// scopeText says which part of a folder an entry is for, "" for all of it.
func scopeText(e api.AccessEntry) string {
	what := map[uint32]string{api.ScopeFiles: "files", api.ScopeFolders: "folders", api.ScopeEverything: "what is"}[e.Scope&api.ScopeEverything]
	switch {
	case e.Scope == api.ScopeEverything:
		return ""
	case what == "":
		return "this folder only"
	case e.Scope&api.ScopeOnce != 0:
		what += " directly"
	}
	if e.Scope&api.ScopeNotHere != 0 {
		return "only " + what + " in it"
	}
	return "this folder and " + what + " in it"
}

// accountIn is the name of an account in width columns. If need be it goes without the machine or domain before it.
func (m *Model) accountIn(name string, width int) string {
	name = clean(name, false)
	if name == "" {
		name = "another kind of entry"
	}
	if m.method.StringWidth(name) > width {
		name = name[strings.LastIndex(name, `\`)+1:]
	}
	return m.method.Truncate(name, max(width, 1), "…")
}

// add puts what is typed into the list, for everything a folder holds as well.
func (w *securityWindow) add() {
	if who := strings.TrimSpace(w.who.String()); who != "" {
		at := slices.IndexFunc(w.rows, func(r accessRow) bool { return r.was.Inherited })
		if at < 0 {
			at = len(w.rows)
		}
		w.rows = slices.Insert(w.rows, at, accessRow{fresh: true, who: who, level: api.AccessRead})
		w.who = field("")
	}
	w.focus, w.moved, w.accounts.at = secWho, true, ""
}

func (w *securityWindow) change() SecurityChange {
	out := SecurityChange{Owner: chosenName(&w.owner, w.form.Owner, w.bits.inside), Inside: w.bits.inside}
	out.On, out.Off = w.bits.changes()
	for _, r := range w.rows {
		same := r.deny == r.was.Deny && r.level == r.was.Level
		switch {
		case r.was.Inherited || r.fresh && r.remove || !r.fresh && !r.remove && same:
			continue
		case r.fresh:
			out.Add = append(out.Add, api.AccessNew{Account: r.who, Deny: r.deny, Level: r.level, Scope: api.ScopeEverything})
			continue
		case !r.remove:
			out.Add = append(out.Add, api.AccessNew{Account: r.was.SID, Deny: r.deny, Level: r.level, Scope: r.was.Scope})
		}
		out.Remove = append(out.Remove, r.was.Raw)
	}
	return out
}

func (w *securityWindow) act(m *Model, key string) {
	if key == permCancel {
		w.cancel(m)
	}
	if key != permGo || w.sending.busy {
		return
	}
	if strings.TrimSpace(w.who.String()) != "" { // it would be lost, or go along without a look at its level
		w.add()
		w.sending.problem = "Added to the list. Choose what it may do, then apply."
		m.relayout()
		return
	}
	c := w.change()
	if c.empty() {
		m.closePopup()
		return
	}
	w.sending.send(m, w, func(done func(string) bool) { w.form.Send(c, done) })
}

func (w *securityWindow) changed(*Model) {
	w.sending.problem = ""
	w.accounts.typed(w.focus)
}

func (w *securityWindow) cancel(m *Model) { m.closePopup() }

func (w *securityWindow) hint() string { return "" }

func (w *securityWindow) tip(key string) string {
	kind, at, _ := strings.Cut(key, ":")
	n, _ := strconv.Atoi(at)
	switch kind + ":" {
	case permName:
		return "Take this name"
	case secSwitch:
		return map[uint32]string{SecurityReadOnly: "Whether the file can only be read", SecurityHidden: "Whether it is left out of most lists",
			SecuritySystem: "Whether it belongs to the system", SecurityInherits: "Take over what the folder above passes on"}[uint32(n)]
	case secDeny:
		return "Allow or deny it for " + clean(w.rows[n].who, false)
	case secRights:
		return "What it says about " + clean(w.rows[n].who, false) + ", the next level"
	case secRemove:
		return "Remove the entry for " + clean(w.rows[n].who, false)
	}
	return map[string]string{permOwner: "The user or group it belongs to, by name or SID", secWho: "Name or SID, such as Users or S-1-5-32-545",
		secAdd: "Add it to the list, which changes nothing before Apply", permInside: "Change what the folder holds in the same way, links are left out"}[key]
}

// key adds what is typed with enter.
func (w *securityWindow) key(m *Model, k tea.Key) {
	if w.focus == secWho && (k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter) && k.Mod == 0 && strings.TrimSpace(w.who.String()) != "" {
		w.add()
		m.relayout()
		return
	}
	before := w.focus
	w.partsWindow.key(m, k)
	w.accounts.keyed(m, before, w.focus, k, w.accountField(w.focus))
}

// accountField is the field of key that names are suggested for, nil for none.
func (w *securityWindow) accountField(key string) *renaming {
	switch key {
	case permOwner:
		return &w.owner
	case secWho:
		return &w.who
	}
	return nil
}

func (w *securityWindow) gesture(m *Model, t target, g Gesture) {
	w.partsWindow.gesture(m, t, g)
	if clicked(g) && t.kind == onItem {
		w.accounts.clicked(m, t.action, w.accountField(t.action))
	}
}

func (w *securityWindow) gone(*Model) bool { return w.lost() }
