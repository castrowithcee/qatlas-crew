package ui

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	trashTitle = "Trash"
	trashAct   = "trash"
	trashHigh  = 28
	trashTime  = "2006-01-02 15:04"
	// trashPart bounds the places that one request to delete names, well below proto.MaxFrame.
	trashPart = 1 << 20
)

// trashWindow is the list of what the trash of one machine holds.
type trashWindow struct {
	window *searchList
	client *client.Client // of the machine it opened for, also if another one shows by now
	where  string
	list   []api.TrashEntry
	read   bool
	busy   string   // what is under way, "" for nothing
	said   string   // what went well last
	fails  []string // what did not
	drawn  trashRows
}

// trashRows are the rows for one search and width, as the trash may hold many thousands.
type trashRows struct {
	words string
	width int
	rows  []listRow
}

// nameHere is the name of the machine that shows, which is not the one of the user.
func (m *Model) nameHere() string { return clean(cmp.Or(m.machine.now.Name, m.side.Host), false) }

// titleHere is title with the name of the machine that shows, if that is not the one of the user.
func (m *Model) titleHere(title string) string {
	if m.side.Host == "" {
		return title
	}
	return title + " on " + m.nameHere()
}

// TrashChoice implements Host.
func (h areaHost) TrashChoice() Choice {
	show := func(m *Model) {
		if !h.gone() {
			m.showTrashOf(h.view())
		}
	}
	return Choice{Label: trashTitle, Msg: frameChoice(show), Key: h.m.boundKey(trashAct, 0)}
}

// showTrash opens the trash of the machine the user looks at.
func (m *Model) showTrash() { m.showTrashOf(m.facingView()) }

func (m *Model) showTrashOf(v *machineView) {
	if !v.c.Can(proto.CapFilesTrash) {
		m.tellOutdated(v.ID, "The trash")
		return
	}
	w := &trashWindow{client: v.c, where: m.placeName(v)}
	title := trashTitle
	if !m.isHere(v.ID) {
		title += " on " + w.where
	}
	w.window = &searchList{
		title: title, hint: "Search the trash", height: trashHigh, pickOnly: true, rows: w.rows,
		buttons: []listButton{
			{key: "enter", label: "Restore", tip: "Put it back where it was", manage: !m.narrow(),
				with: func(id string) bool { e, ok := w.entry(id); return ok && e.From != "" },
				run: func(m *Model, _ *searchList, id string) {
					if e, ok := w.entry(id); ok && e.From != "" {
						w.restore(m, e)
					}
				}},
			{key: "delete", label: "Delete for good", tip: "It cannot be taken back", manage: !m.narrow(),
				with: func(id string) bool { _, ok := w.entry(id); return ok },
				run: func(m *Model, _ *searchList, id string) {
					if e, ok := w.entry(id); ok {
						w.askErase(m, e)
					}
				}},
			{key: "ctrl+e", label: "Empty", tip: "Delete everything in it for good", manage: !m.narrow(),
				with: func(string) bool { return w.busy == "" && len(w.list) > 0 },
				run: func(m *Model, _ *searchList, _ string) {
					if w.busy == "" && len(w.list) > 0 {
						w.askEmpty(m)
					}
				}},
			{key: "esc", label: "Close", tip: "Close the list", main: true,
				run: func(m *Model, _ *searchList, _ string) { m.closePopup() }},
		},
	}
	m.show(w.window)
	w.load(m)
}

func whyNot(err error) string { return cmp.Or(client.Complaint(err), err.Error()) }

// entry is the one with that id, false while something is under way.
func (w *trashWindow) entry(id string) (api.TrashEntry, bool) {
	i := slices.IndexFunc(w.list, func(e api.TrashEntry) bool { return e.ID == id })
	if i < 0 || w.busy != "" {
		return api.TrashEntry{}, false
	}
	return w.list[i], true
}

// tell shows what became of the last action.
func (w *trashWindow) tell(m *Model) {
	w.drawn = trashRows{}
	w.window.warnings, w.window.below = undoLines(w.fails), nil
	if w.said != "" {
		w.window.below = undoLines([]string{w.said})
	}
	m.relayout()
}

func (w *trashWindow) load(m *Model) {
	w.busy = "Reading..."
	w.part(m, 0, nil, w.client.Can(proto.CapFilesSudo) && w.client.Sudo.Usable())
	w.tell(m)
}

// part reads what the trash holds from offset on, with sudo also that of root.
func (w *trashWindow) part(m *Model, offset int, got []api.TrashEntry, sudo bool) {
	w.client.Call(api.MethodTrashList, api.TrashList{Offset: offset, Sudo: sudo}, func(res json.RawMessage, err error) {
		if sudo && refusedWith(err, api.CodeSudoClosed) {
			w.client.Sudo.Open = false
			w.part(m, 0, nil, false)
			return
		}
		var part api.Trash
		if err == nil {
			err = json.Unmarshal(res, &part)
		}
		for _, e := range part.Entries { // what came meanwhile moves some into the next part
			if offset == 0 || !slices.ContainsFunc(got, func(x api.TrashEntry) bool { return x.ID == e.ID }) {
				got = append(got, e)
			}
		}
		if err == nil && part.Next > offset {
			w.part(m, part.Next, got, sudo)
			return
		}
		w.busy, w.read, w.list = "", err == nil, got
		if err != nil {
			w.list = nil
			w.fails = append(w.fails, whyNot(err))
		}
		w.tell(m)
	})
}

// ofRoot counts the entries that lie in the trash of root.
func ofRoot(which []api.TrashEntry) (n int) {
	for _, e := range which {
		if e.Root {
			n++
		}
	}
	return n
}

// reaching runs do once it can reach all of which. not names what has not been done without.
func (w *trashWindow) reaching(m *Model, which []api.TrashEntry, verb, not string, do func(fresh bool)) {
	n := ofRoot(which)
	if n == 0 {
		do(false)
		return
	}
	about := verb + " " + which[0].From
	if len(which) > 1 {
		about = verb + " " + counted(n, "entry", "entries") + " in the trash of root"
	}
	m.withSudoOn(w.client, Unlock{About: about, Verb: verb, Run: do, Fail: func(why string) {
		w.fails = append(w.fails, not+": "+cmp.Or(why, "only sudo reaches the trash of root"))
		w.load(m)
	}})
}

func (w *trashWindow) restore(m *Model, e api.TrashEntry) {
	w.busy, w.said, w.fails = "Restoring...", "", nil
	w.reaching(m, []api.TrashEntry{e}, "Restore", "Not restored: "+e.Name, func(fresh bool) { w.putBack(m, e, fresh) })
	w.tell(m)
}

func (w *trashWindow) putBack(m *Model, e api.TrashEntry, fresh bool) {
	w.client.Call(api.MethodTrashRestore, api.TrashRestore{TrashEntryAt: e.TrashEntryAt, Sudo: e.Root}, func(res json.RawMessage, err error) {
		if !fresh && refusedWith(err, api.CodeSudoClosed) {
			w.client.Sudo.Open = false
			w.restore(m, e)
			return
		}
		var done api.TrashOutcome
		if err == nil {
			err = json.Unmarshal(res, &done)
		}
		switch {
		case err != nil:
			w.fails = []string{"Not restored: " + whyNot(err)}
		case done.Status != api.FileRestored:
			w.fails = []string{"Not restored: " + e.Name + ": " + done.Reason}
		default:
			w.said = "Restored " + e.From
			if done.Beside != "" {
				w.said = "Restored as " + done.Beside + ", another file has its old place"
			}
			m.tellUndone(w.client, FilesArrived{})
		}
		w.load(m)
	})
}

func (w *trashWindow) askErase(m *Model, e api.TrashEntry) {
	line := "Delete " + e.Name + " for good?"
	if e.From != "" {
		line = "Delete " + e.Name + " from " + trashFolder(e) + " for good?"
	}
	w.ask(m, "Delete for good?", "Delete", []string{line, "It cannot be restored after this."}, []api.TrashEntry{e})
}

// askEmpty asks about what the list has read, so that nothing goes that came since.
func (w *trashWindow) askEmpty(m *Model) {
	lines := []string{fmt.Sprintf("%d entries on %s are deleted for good.", len(w.list), w.where)}
	if len(w.list) == 1 {
		lines[0] = "1 entry on " + w.where + " is deleted for good."
	}
	if n := ofRoot(w.list); n > 0 {
		lines = append(lines, "Of them, "+counted(n, "lies", "lie")+" in the trash of root.")
	}
	if len(w.window.words()) > 0 {
		lines = append(lines, "Also those that the search leaves out.")
	}
	w.ask(m, "Empty the trash?", "Empty", lines, slices.Clone(w.list))
}

func (w *trashWindow) ask(m *Model, title, yes string, lines []string, which []api.TrashEntry) {
	m.show(&dialog{
		title: title, lines: undoLines(lines), buttons: []string{yes, "Cancel"}, under: w.window,
		tips: []string{"It cannot be taken back", "Keep it in the trash"},
		picks: []func(*Model){func(m *Model) {
			w.busy, w.said, w.fails = "Deleting...", "", nil
			w.remove(m, which)
			w.tell(m)
		}, nil},
	})
}

func (w *trashWindow) remove(m *Model, which []api.TrashEntry) {
	w.reaching(m, which, "Delete", "Not deleted", func(fresh bool) { w.erase(m, which, fresh) })
}

// erase deletes the entries which for good, in as many requests as it takes.
func (w *trashWindow) erase(m *Model, which []api.TrashEntry, fresh bool) {
	var p api.TrashErase
	for size := 0; len(p.Entries) < len(which); {
		e := which[len(p.Entries)].TrashEntryAt
		if size += 2*len(e.From) + 100; size > trashPart && len(p.Entries) > 0 {
			break
		}
		p.Entries = append(p.Entries, e)
	}
	now, rest := which[:len(p.Entries)], which[len(p.Entries):]
	p.Sudo = ofRoot(now) > 0
	w.client.Call(api.MethodTrashErase, p, func(res json.RawMessage, err error) {
		if p.Sudo && !fresh && refusedWith(err, api.CodeSudoClosed) {
			w.client.Sudo.Open = false
			w.remove(m, which)
			return
		}
		var done api.TrashErased
		if err == nil {
			err = json.Unmarshal(res, &done)
		}
		for i, one := range done.Entries[:min(len(done.Entries), len(now))] {
			if one.Status != api.FileGone {
				w.fails = append(w.fails, "Not deleted: "+now[i].Name+": "+one.Reason)
			}
		}
		if err == nil && len(rest) > 0 {
			w.erase(m, rest, false)
			return
		}
		if err != nil {
			w.fails = append(w.fails, "Not deleted: "+whyNot(err))
		}
		w.load(m)
	})
}

// trashFolder is the folder an entry was in, as its machine writes it.
func trashFolder(e api.TrashEntry) string { return strings.TrimSuffix(e.From, e.Name) }

func (w *trashWindow) rows(m *Model, words []string, _, width int) []listRow {
	key := strings.Join(words, " ")
	if d := &w.drawn; d.rows == nil || d.words != key || d.width != width {
		*d = trashRows{key, width, w.makeRows(m, words, width)}
	}
	return w.drawn.rows
}

func (w *trashWindow) makeRows(m *Model, words []string, width int) (out []listRow) {
	note := func(text string) { out = append(out, listRow{spans: []span{{" " + text, look.Current().Quiet}}}) }
	if w.busy != "" {
		note(w.busy)
	}
	if w.read && len(w.list) == 0 {
		note("The trash of " + w.where + " is empty.")
	}
	zone := m.now().Location()
	for _, e := range w.list {
		name, from, when := clean(e.Name, false), clean(trashFolder(e), false), ""
		if e.From == "" {
			from = "The trash does not say where it was."
		}
		if e.Root {
			from = "Trash of root: " + from
		}
		if e.Deleted != 0 {
			when = time.UnixMilli(e.Deleted).In(zone).Format(trashTime)
		}
		if holdsAll(name+" "+from, words) {
			out = append(out, m.trashRow(e, name, from, when, width)...)
		}
	}
	return out
}

// trashRow shows an entry in three columns, in the narrow view with its place and time below its name. Nothing of the
// place is cut off, since that is where Restore puts it.
func (m *Model) trashRow(e api.TrashEntry, name, from, when string, width int) (out []listRow) {
	quiet, bold := look.Current().Quiet, uv.Style{Attrs: uv.AttrBold}
	icon := look.FileIcon(e.Name)
	if e.Kind == api.FileKindDir {
		icon = look.IconFolder
	}
	styles, column := m.iconStyles(), m.iconWidth()
	add := func(spans ...span) {
		lead := span{" " + m.pad("", column), quiet}
		if len(out) == 0 {
			lead.text = " " + m.pad(styles.Icon(icon), column)
		}
		out = append(out, listRow{id: e.ID, tail: len(out) > 0, spans: append([]span{lead}, spans...)})
	}
	room := max(width-column-2, 1)
	if m.narrow() {
		for _, line := range m.pieces(name, room) {
			add(span{line, bold})
		}
		for _, line := range m.pieces(strings.TrimSpace(from+" "+when), room) {
			add(span{line, quiet})
		}
		return out
	}
	left := room * 2 / 5
	right := max(room-left-len(trashTime)-4, 1)
	names, places := m.pieces(name, left), m.pieces(from, right)
	for i := range max(len(names), len(places)) {
		at := func(lines []string) string {
			if i < len(lines) {
				return lines[i]
			}
			return ""
		}
		third := ""
		if i == 0 {
			third = "  " + when
		}
		add(span{m.pad(at(names), left), bold}, span{"  " + m.pad(at(places), right) + third, quiet})
	}
	return out
}

// pieces is wrapped, but quick for a text that fits.
func (m *Model) pieces(text string, width int) []string {
	if m.method.StringWidth(text) <= width {
		return []string{text}
	}
	return wrapped(m, text, width)
}
