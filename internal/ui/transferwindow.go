package ui

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	transfersWidth = 64
	transferBar    = 25
	// transferNames is how many entries of a transfer are named.
	transferNames = 3

	transferClose  = "Close"
	transferStop   = "Stop"
	transferRetry  = "Try again"
	transferForget = "Remove"
	transferShow   = "Show in folder"
)

// transferWindow shows what is and was copied, the newest first. The buttons are about the chosen one.
type transferWindow struct {
	job    int    // the chosen one
	button string // the chosen button, by its label: another one that takes its place is not pressed for it
	first  int    // the first line that shows

	Selection
}

// transferLine is a line of the window and the transfer it is about, 0 for none.
type transferLine struct {
	job   int
	spans []span
	sep   string // what stands before it in the text
}

func (m *Model) showTransfers() {
	m.transfers.unseen = ""
	m.show(&transferWindow{})
	m.followTransfers()
}

// chosen is the chosen transfer: at first one that runs, else the newest. It stays when others come and go.
func (w *transferWindow) chosen(m *Model) (transfer.Job, bool) {
	jobs := m.transfers.jobs
	if i := slices.IndexFunc(jobs, func(j transfer.Job) bool { return j.ID == w.job }); i >= 0 {
		return jobs[i], true
	}
	if on := m.transfers.running(); len(on) > 0 {
		jobs = on
	}
	if len(jobs) == 0 {
		return transfer.Job{}, false
	}
	w.job = jobs[len(jobs)-1].ID
	return jobs[len(jobs)-1], true
}

func (w *transferWindow) buttons(m *Model) []windowButton {
	labels := []string{transferClose}
	if j, ok := w.chosen(m); ok && !j.State.Over() {
		labels = append(labels, transferStop)
	} else if ok {
		if j.State != transfer.Done || j.Trouble > 0 {
			labels = append(labels, transferRetry)
		}
		if m.canShow(j) {
			labels = append(labels, transferShow)
		}
		labels = append(labels, transferForget)
	}
	if !slices.Contains(labels, w.button) {
		w.button = transferClose
	}
	var out []windowButton
	for i, label := range labels {
		out = append(out, windowButton{label: label, surface: "transfer:" + label, target: target{kind: onItem, action: label},
			main: i == 0, chosen: label == w.button})
	}
	return out
}

func (w *transferWindow) layout(m *Model) (windowLayout, []transferLine) {
	win := popupWindow{title: "Transfers", width: transfersWidth, fills: true, buttons: w.buttons(m)}
	lines := w.lines(m, win.room(m))
	win.rows = len(lines)
	l := win.layout(m)
	w.first = max(min(w.first, len(lines)-l.content.Height), 0)
	return l, lines
}

func (w *transferWindow) lines(m *Model, width int) (out []transferLine) {
	jobs := m.transfers.jobs
	if len(jobs) == 0 {
		return []transferLine{{spans: []span{{"Nothing is on its way.", look.Current().Quiet}}}}
	}
	chosen, _ := w.chosen(m)
	for i := len(jobs) - 1; i >= 0; i-- {
		j := jobs[i]
		if len(out) > 0 {
			out = append(out, transferLine{sep: "\n"})
		}
		add := func(style uv.Style, text string) {
			pieces := wrapped(m, clean(text, false), width)
			seps := WrapSeps(clean(text, false), pieces)
			for n, piece := range pieces {
				out = append(out, transferLine{j.ID, []span{{piece, style}}, seps[n]})
			}
		}
		title := uv.Style{Attrs: uv.AttrBold}
		if len(jobs) > 1 && j.ID == chosen.ID {
			title = look.Current().Selected
		}
		add(title, transferTitle(j))
		for _, name := range transferEntries(j) {
			add(look.Current().Quiet, name)
		}
		add(look.Current().Quiet, "Into "+folderOf(j.Order.To.At))
		out = append(out, transferLine{j.ID, barSpans(transferPercent(j)), "\n"})
		text, bad := transferStand(j)
		style := uv.Style{}
		if bad {
			style = behindStyle()
		}
		add(style, text)
		problems := j.Problems
		if j.ID != chosen.ID {
			problems = problems[:min(len(problems), transferNames)]
		}
		for _, p := range problems {
			add(uv.Style{}, p.Path+": "+p.Reason)
		}
		if more := j.Trouble - len(problems); more > 0 {
			add(uv.Style{}, "and "+strconv.Itoa(more)+" more")
		}
	}
	return out
}

func transferTitle(j transfer.Job) string {
	from, to := j.Order.From, j.Order.To
	if stays(j.Order) {
		return transferVerb(j.Order) + " on " + from.Name
	}
	if from.Machine == to.Machine {
		return transferVerb(j.Order)
	}
	return transferVerb(j.Order) + " from " + from.Name + " to " + to.Name
}

func transferEntries(j transfer.Job) (out []string) {
	paths := j.Order.Paths
	for _, p := range paths[:min(len(paths), transferNames)] {
		out = append(out, path.Base(p))
	}
	if more := len(paths) - transferNames; more > 0 {
		out = append(out, "and "+strconv.Itoa(more)+" more")
	}
	return out
}

func barSpans(percent int) []span {
	full := percent * transferBar / 100
	return []span{{strings.Repeat("█", full), look.Current().Accent}, {strings.Repeat("░", transferBar-full), look.Current().Quiet},
		{" " + strconv.Itoa(percent) + " %", uv.Style{}}}
}

// transferStand says in words how a transfer stands, and whether that is bad.
func transferStand(j transfer.Job) (text string, bad bool) {
	count := fmt.Sprintf("%d of %s, %s of %s", j.EntriesDone, counted(j.Entries, "entry", "entries"), SizeText(j.BytesDone), SizeText(j.Bytes))
	missing := counted(j.Trouble, "entry", "entries") + " not copied:"
	if j.Order.Move {
		missing = counted(j.Trouble, "entry", "entries") + " not moved. What is incomplete also stays at its old place:"
	}
	if text, bad, ok := packStand(j); ok {
		return text, bad
	}
	switch {
	case j.State == transfer.Preparing:
		return "Looking at what there is to copy", false
	case j.State == transfer.Asking:
		return "Waits for your answer: " + counted(len(j.Taken), "name is", "names are") + " taken", false
	case j.State == transfer.Failed:
		return "Not finished: " + transferProblem(j.Err), true
	case j.State == transfer.Stopped:
		if j.Order.Move {
			count += ", what has not moved yet stays"
		}
		return "Stopped after " + count, false
	case j.Trouble > 0:
		return count + ", " + missing, true
	case j.State == transfer.Done && j.Entries == 0:
		return "Nothing copied", false
	}
	return count, false
}

// SizeText writes a number of bytes for the user.
func SizeText(n int64) string {
	size := float64(n)
	for _, unit := range []string{"KB", "MB", "GB"} {
		if size /= 1024; size < 1000 {
			if n < 1024 {
				return strconv.FormatInt(n, 10) + " B"
			}
			return fmt.Sprintf("%.1f %s", size, unit)
		}
	}
	return fmt.Sprintf("%.1f TB", size/1024)
}

func (w *transferWindow) gone(*Model) bool { return false }

func (w *transferWindow) paste(*Model, string) {}

func (w *transferWindow) scroll(m *Model, by int) {
	w.first = max(w.first+by, 0) // layout holds it back at the end
	m.relayout()
}

// choose goes by from the chosen transfer to another one, or scrolls where there is none.
func (w *transferWindow) choose(m *Model, by int) {
	jobs := m.transfers.jobs
	now, ok := w.chosen(m)
	if ok && w.reveal(m, now.ID) {
		return
	}
	at := slices.IndexFunc(jobs, func(j transfer.Job) bool { return j.ID == now.ID }) - by // the newest is first
	if at < 0 || at >= len(jobs) {
		w.scroll(m, by)
		return
	}
	w.pick(m, jobs[at].ID)
}

// reveal brings the chosen transfer back into view and reports whether none of it showed.
func (w *transferWindow) reveal(m *Model, job int) bool {
	l, lines := w.layout(m)
	end := min(w.first+l.content.Height, len(lines))
	if l.content.Height == 0 || slices.ContainsFunc(lines[min(w.first, end):end], func(one transferLine) bool { return one.job == job }) {
		return false
	}
	w.pick(m, job)
	return true
}

// pick chooses a transfer and brings its start into view.
func (w *transferWindow) pick(m *Model, job int) {
	w.job = job
	l, lines := w.layout(m)
	from := slices.IndexFunc(lines, func(one transferLine) bool { return one.job == job })
	rows := 0
	for _, one := range lines {
		if one.job == job {
			rows++
		}
	}
	w.first = max(min(w.first, from), min(from, from+rows-l.content.Height))
	m.relayout()
}

func (w *transferWindow) press(m *Model, label string) {
	j, ok := w.chosen(m)
	switch {
	case ok && label != transferClose && w.reveal(m, j.ID):
		return
	case label == transferClose || !ok:
		m.closePopup()
		return
	case label == transferStop:
		m.transfers.all.Stop(j.ID)
	case label == transferShow:
		m.showInFolder(j)
	case label == transferForget:
		m.transfers.all.Remove(j.ID)
		delete(m.transfers.states, j.ID)
	case label == transferRetry:
		m.retryTransfer(j)
	}
	m.followTransfers()
}

// retryTransfer goes on with what a transfer has not copied yet.
func (m *Model) retryTransfer(j transfer.Job) {
	from, to := j.Order.From, j.Order.To
	for _, p := range []*transfer.Place{&from, &to} {
		if why := m.reach(p); why != "" {
			m.cannotReach(m.pop, "Not copied", *p, why)
			return
		}
	}
	m.transfers.states[j.ID] = transfer.Preparing
	m.transfers.all.Retry(j.ID)
}

func (w *transferWindow) key(m *Model, k tea.Key) {
	l, _ := w.layout(m)
	page := max(l.content.Height-1, 1)
	switch k.Code {
	case tea.KeyEscape:
		m.closePopup()
	case tea.KeyEnter, tea.KeyKpEnter:
		w.press(m, w.button)
	case tea.KeyTab, tea.KeyLeft, tea.KeyRight:
		by := 1
		if k.Code == tea.KeyLeft || k.Mod&tea.ModShift != 0 {
			by = -1
		}
		order := footOrder(l.buttons)
		at := slices.IndexFunc(order, func(i int) bool { return l.buttons[i].chosen })
		w.button = l.buttons[order[(at+by+len(order))%len(order)]].label
		m.relayout()
	case tea.KeyUp, tea.KeyKpUp:
		w.choose(m, -1)
	case tea.KeyDown, tea.KeyKpDown:
		w.choose(m, 1)
	case tea.KeyPgUp, tea.KeyKpPgUp:
		w.scroll(m, -page)
	case tea.KeyPgDown, tea.KeyKpPgDown:
		w.scroll(m, page)
	}
}

func (w *transferWindow) place(m *Model, add func(Surface, target)) {
	l, lines := w.layout(m)
	l.place(m, add)
	if len(m.transfers.jobs) < 2 {
		return
	}
	for i := range min(l.content.Height, len(lines)-w.first) {
		if job := lines[w.first+i].job; job != 0 {
			add(Surface{ID: "transferline:" + strconv.Itoa(w.first+i), Rect: Rect{l.content.X, l.content.Y + i, l.content.Width, 1}},
				target{kind: onItem, row: job})
		}
	}
}

func (w *transferWindow) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		w.scroll(m, g.Steps*wheelRows)
	case w.Gesture(w.text(m), g, g.X, g.Y):
		m.dirty = true
	case g.Kind == Click && t.kind == onOutside:
		m.closePopup()
	case !clicked(g) || t.kind != onItem:
	case t.action != "":
		w.press(m, t.action)
	default:
		w.pick(m, t.row)
	}
}

// text is what the mouse selects, such as the reason of an error.
func (w *transferWindow) text(m *Model) Text {
	return Text{Scroll: func(by int) { w.scroll(m, by) }, Area: func() TextArea {
		l, lines := w.layout(m)
		return TextArea{Area: l.content, Top: w.first, Len: len(lines), Width: m.method.StringWidth, Row: func(i int) TextRow {
			var row strings.Builder
			for _, s := range lines[i].spans {
				row.WriteString(s.text)
			}
			return TextRow{X: l.content.X, Text: row.String(), Sep: lines[i].sep}
		}}
	}}
}

func (w *transferWindow) bars(m *Model) []Bar {
	l, lines := w.layout(m)
	bar := look.Scrollbar{Total: len(lines), Height: l.content.Height, Top: w.first}
	return []Bar{{X: l.content.X + l.content.Width, Y: l.content.Y, Scrollbar: bar, Move: func(top int) {
		w.first = top
		m.relayout()
	}}}
}

func (w *transferWindow) draw(m *Model, c *canvas) *tea.Cursor {
	l, lines := w.layout(m)
	l.draw(m, c)
	for i := range min(l.content.Height, len(lines)-w.first) {
		c.line(l.content.X, l.content.Y+i, l.content.Width, lines[w.first+i].spans...)
	}
	markText(c, w.Marked())
	return nil
}
