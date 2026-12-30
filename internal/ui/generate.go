package ui

import (
	"encoding/json"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/secretfill"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The window that makes a password or key. A value lives in the window and goes where it was asked for, or to the
// clipboard with "Copy". It is never kept, logged or said in a message.

const (
	generateWidth = 64
	previewMost   = 6 // rows of a long value that show

	genAnother = "another"
	genCopy    = "copy"
	genInsert  = "insert"
	genCancel  = "cancel"
	genLength  = "length"
	genSymbols = "symbols"
	genKind    = "kind:"
	genChip    = "len:"

	generateCommand = "Generate a password or key"
)

var (
	secretKinds   = []string{"Password", "Hex", "Base64", "UUID"}
	secretLengths = []int{16, 24, 32, 48, 64}
)

type generateWindow struct {
	partsWindow
	opts    secretfill.Options
	length  renaming
	value   string
	problem string

	label  string // of the main button
	agent  string // that will read what is sent, "" for none
	quiet  string // said at the left of the foot
	put    func(m *Model, value string)
	lost   func(m *Model) bool
	source func(secretfill.Options) (string, error)
}

func (m *Model) newGenerateWindow(label string, put func(*Model, string), lost func(*Model) bool) *generateWindow {
	w := &generateWindow{label: label, put: put, lost: lost, source: m.side.newSecret}
	w.opts = secretfill.Options{Format: secretfill.Password, Length: secretfill.DefaultLength}
	if f := secretfill.Format(m.side.SecretKind); f <= secretfill.UUID {
		w.opts.Format = f
	}
	if n := m.side.SecretLength; n >= secretfill.MinLength && n <= secretfill.MaxLength {
		w.opts.Length = n
	}
	w.opts.Symbols = m.side.SecretSymbols
	w.length = newRenaming(strconv.Itoa(w.opts.Length))
	w.partsWindow = partsWindow{of: w, focus: genInsert, main: genInsert}
	w.make()
	return w
}

// make draws a new value with the choices of the window.
func (w *generateWindow) make() {
	o := w.opts
	if o.Format == secretfill.UUID {
		o.Length = 0
	}
	o.Symbols = o.Symbols && o.Format == secretfill.Password
	w.value, w.problem = "", ""
	n, err := strconv.Atoi(strings.TrimSpace(w.length.String()))
	if o.Format != secretfill.UUID && (err != nil || n < secretfill.MinLength || n > secretfill.MaxLength) {
		w.problem = "The length is a number from " + strconv.Itoa(secretfill.MinLength) + " to " +
			strconv.Itoa(secretfill.MaxLength) + "."
		return
	}
	if o.Format != secretfill.UUID {
		o.Length, w.opts.Length = n, n
	}
	value, err := w.source(o)
	if err != nil {
		w.problem = err.Error()
		return
	}
	w.value = value
}

// remember keeps the kind and length chosen last, never a value.
func (m *Model) rememberSecret(o secretfill.Options) {
	m.side.SecretSymbols = o.Symbols
	if m.side.SecretKind == int(o.Format) && m.side.SecretLength == o.Length {
		return
	}
	m.side.SecretKind, m.side.SecretLength = int(o.Format), o.Length
	m.side.save()
}

func (w *generateWindow) frame(*Model) popupWindow {
	insert := windowChoice(genInsert, w.label, "Put the value in", w.focus)
	insert.main = true
	cancel := windowChoice(genCancel, "Cancel", "Close without a value", w.focus)
	cancel.cancel = true
	return popupWindow{title: "Generate", width: generateWidth, fills: true,
		manage: []windowButton{windowChoice(genAnother, "Another", "Make another value", w.focus),
			windowChoice(genCopy, "Copy", "Copy the value to the clipboard", w.focus)},
		buttons: []windowButton{insert, cancel}}
}

func (w *generateWindow) build(m *Model, width int) partBuild {
	b := partBuild{m: m, focus: w.focus, width: width}
	var kinds []formChip
	for i, name := range secretKinds {
		kinds = append(kinds, pick(genKind+name, name, int(w.opts.Format) == i, func() {
			w.opts.Format = secretfill.Format(i)
			w.make()
			m.rememberSecret(w.opts)
		}))
	}
	b.chips(kinds)
	if w.opts.Format != secretfill.UUID {
		w.buildLength(&b)
	}
	if w.opts.Format == secretfill.Password {
		w.buildSymbols(&b)
	}
	w.buildValue(&b)
	return b
}

func (w *generateWindow) buildLength(b *partBuild) {
	m := b.m
	b.y++
	if w.opts.Format == secretfill.Password {
		b.label("Characters")
	} else {
		b.label("Random bytes")
	}
	var chips []formChip
	for _, n := range secretLengths {
		s := strconv.Itoa(n)
		chips = append(chips, pick(genChip+s, s, w.length.String() == s, func() {
			w.length = newRenaming(s)
			w.make()
			m.rememberSecret(w.opts)
		}))
	}
	b.chips(chips)
	b.input(genLength, &w.length, 0, min(12, b.width), fieldRows, "Length")
	b.y += fieldRows
}

func (w *generateWindow) buildSymbols(b *partBuild) {
	mark := "□"
	if w.opts.Symbols {
		mark = "■"
	}
	label := " " + mark + " Special characters "
	b.button(formChip{key: genSymbols, label: label, style: look.Current().Button, act: func() {
		w.opts.Symbols = !w.opts.Symbols
		b.m.side.SecretSymbols = w.opts.Symbols
		w.make()
	}}, 0, min(b.m.method.StringWidth(label), b.width))
	b.y++
	b.text("never $ # or quotes, they mean something in such files", look.Current().Quiet)
}

func (w *generateWindow) buildValue(b *partBuild) {
	b.y++
	if w.problem != "" {
		for _, row := range b.m.messageRows(look.LevelWarning, b.width, w.problem) {
			b.parts = append(b.parts, formPart{r: Rect{0, b.y, b.width, 1}, draw: func(c *canvas, r Rect) *tea.Cursor {
				b.m.drawMessageRow(c, r.X, r.Y, r.Width, row)
				return nil
			}})
			b.y++
		}
		return
	}
	style := uv.Style{Bg: look.Current().Field.Bg}
	rows := b.m.method.Wrap(w.value, max(b.width-2, 1), "")
	for i, row := range strings.Split(rows, "\n") {
		if i == previewMost {
			break
		}
		if i == previewMost-1 && strings.Count(rows, "\n") >= previewMost {
			row = b.m.method.Truncate(row, max(b.width-3, 1), "") + "…"
		}
		pad := strings.Repeat(" ", max(b.width-2-b.m.method.StringWidth(row), 0))
		b.line(span{" " + row + pad + " ", style})
	}
	b.label(strconv.Itoa(len(w.value)) + " characters")
	if w.agent != "" {
		text := w.agent + " and its provider can read this value once it is sent."
		for _, row := range b.m.messageRows(look.LevelWarning, b.width, text) {
			b.parts = append(b.parts, formPart{r: Rect{0, b.y, b.width, 1}, draw: func(c *canvas, r Rect) *tea.Cursor {
				b.m.drawMessageRow(c, r.X, r.Y, r.Width, row)
				return nil
			}})
			b.y++
		}
	}
}

func (w *generateWindow) act(m *Model, key string) {
	switch key {
	case genAnother:
		w.make()
	case genCopy:
		if w.value != "" {
			m.clip, m.copySaid = w.value, "Value copied"
			m.rememberSecret(w.opts)
		}
	case genInsert:
		if w.value != "" {
			m.rememberSecret(w.opts)
			m.closePopup()
			w.put(m, w.value)
		}
	case genCancel:
		w.cancel(m)
	}
}

func (w *generateWindow) changed(m *Model) {
	w.make()
	if w.value != "" {
		m.rememberSecret(w.opts)
	}
}

func (w *generateWindow) cancel(m *Model) { m.closePopup() }
func (w *generateWindow) hint() string    { return w.quiet }

func (w *generateWindow) tip(key string) string {
	switch {
	case strings.HasPrefix(key, genKind):
		return "Make a value of this kind"
	case strings.HasPrefix(key, genChip):
		return "Make a value of this length"
	case key == genLength:
		return "Type any length"
	}
	return "Add characters such as - _ . + = ^ /"
}

func (w *generateWindow) gone(m *Model) bool {
	return w.lost != nil && w.lost(m)
}

// Generate implements Host.
func (h areaHost) Generate(replaces bool, put func(value string) tea.Msg) {
	if h.gone() {
		return
	}
	label := "Insert"
	if replaces {
		label = "Replace selection"
	}
	m := h.m
	m.show(m.newGenerateWindow(label, func(_ *Model, value string) { h.sending(put(value))(m) },
		func(*Model) bool { return h.gone() }))
}

// generateInto makes a value for the input of a pane. It is pasted and never sent.
func (m *Model) generateInto(pane state.ID) {
	if _, tab := m.paneByID(pane); tab == nil || m.away() {
		return
	}
	agent := clean(m.client.Pane(pane).Agent, false)
	into := agent
	if into == "" {
		into = "shell"
	}
	host := m.machine.now.ID
	w := m.newGenerateWindow("Insert into "+into, func(m *Model, value string) { m.insertSecret(pane, value) },
		func(m *Model) bool { _, tab := m.paneByID(pane); return tab == nil || m.machine.now.ID != host })
	w.agent, w.quiet = agent, "Nothing is sent"
	m.show(w)
}

func (m *Model) insertSecret(pane state.ID, value string) {
	m.focusPane(pane)
	m.noteTyped(pane)
	m.client.Call(api.MethodPanePaste, api.PanePaste{Pane: pane, Text: value}, func(_ json.RawMessage, err error) {
		if err != nil {
			m.hintRefused("Not inserted: " + reasonOf(err))
		}
	})
}

// generateCommands offer a value for the terminal used last, unless an editor has its own.
func (m *Model) generateCommands(s commandScope) []command {
	pane := m.terminal()
	if pane == "" || m.away() || m.inFiles() {
		return nil
	}
	for _, c := range s.actions {
		if c.name == "Generate" {
			return nil
		}
	}
	return []command{{id: "generate", name: generateCommand, desc: "Password, hex, Base64 or UUID, into the terminal",
		also: "secret token uuid random", icon: look.ActionIcon(generateCommand),
		run: func(m *Model) { m.generateInto(pane) }}}
}
