package files

import (
	"path"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/secretfill"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Passwords and keys in the editor. The window of the frame makes the values, which only come into the text.

const (
	doGenerate = "generate"
	doFill     = "fill_values"
)

// places are the empty values of the text after changes changes of it.
type places struct {
	changes int
	fields  []secretfill.Field
}

type (
	secretMsg struct {
		b     *buffer
		value string
	}
	fillMsg struct {
		b        *buffer
		revision uint64
		fields   []secretfill.Field
		values   []string
	}
	editCopyMsg struct{ b *buffer }
)

// empty are the places of the text that want a value. A text too large to search has none.
func (b *buffer) empty() []secretfill.Field {
	if b.large {
		return nil // not even the text is made for it, which takes its time
	}
	if b.places == nil || b.places.changes != b.changes {
		text, _ := b.editor.Snapshot()
		fields, _ := secretfill.Find(text)
		b.places = &places{b.changes, fields}
	}
	return b.places.fields
}

// secretButtons stand above the editor.
func (f *File) secretButtons() []look.Action {
	b := f.buf
	if b.compare != nil {
		return nil
	}
	out := []look.Action{{ID: doGenerate, Label: "Generate"}}
	if n := len(b.empty()); n > 0 {
		out = append(out, look.Action{ID: doFill, Label: "Fill values " + strconv.Itoa(n)})
	}
	return out
}

func (f *File) generate(b *buffer) {
	if b.compare != nil {
		return
	}
	f.host.Generate(b.editor.Selected(), func(value string) tea.Msg { return secretMsg{b, value} })
}

func (f *File) insertSecret(msg secretMsg) {
	b := msg.b
	if f.buf != b || !f.Editing() {
		return
	}
	b.editor.Update(look.Press("esc")) // an open search would take the paste
	res, _ := b.editor.Paste(msg.value)
	f.editResult(b, res)
}

func (f *File) fillValues(b *buffer) {
	if b.compare != nil {
		return
	}
	if b.large {
		b.say("Fill values is off: the text is too large to search.", false)
		return
	}
	_, revision := b.editor.Snapshot()
	fields := b.empty()
	f.host.FillValues(path.Base(f.path), fields, func(values []string) tea.Msg {
		return fillMsg{b, revision, fields, values}
	})
}

// fill puts the values into their places in one step.
func (f *File) fill(msg fillMsg) {
	b := msg.b
	if f.buf != b || !f.Editing() {
		return
	}
	var ranges []tui.EditorRange
	for i, field := range msg.fields {
		if value := msg.values[i]; value != "" {
			ranges = append(ranges, tui.EditorRange{From: field.From, To: field.To, Text: field.Replacement(value)})
		}
	}
	res, handled := b.editor.ReplaceRanges(msg.revision, ranges)
	if !handled || res.Err != nil {
		b.say("Nothing was filled: the text changed meanwhile or would become too large.", true)
		return
	}
	f.editResult(b, res)
	what := " values filled, not saved yet"
	if len(ranges) == 1 {
		what = " value filled, not saved yet"
	}
	b.say(strconv.Itoa(len(ranges))+what, false)
}

func (f *File) copyEdited(b *buffer) {
	if f.buf == b {
		res, _ := b.editor.Update(look.Press(keyCopy))
		f.editResult(b, res)
	}
}

// textMenu is the menu of the text of the editor.
func (f *File) textMenu(b *buffer, x, y int) {
	var choices []ui.Choice
	if b.editor.Selected() {
		choices = append(choices, ui.Choice{Label: "Copy", Msg: editCopyMsg{b}, Key: keyCopy}, ui.Choice{})
	}
	choices = append(choices, ui.Choice{Label: "Generate...", Msg: ui.ActionMsg{ID: doGenerate}})
	if b.large || len(b.empty()) > 0 {
		choices = append(choices, ui.Choice{Label: "Fill values...", Msg: ui.ActionMsg{ID: doFill}})
	}
	f.host.OpenMenu(x, y, choices)
}

// touchWidth is the widest area that takes a long press for the menu of the text. A wider one is used with a
// mouse, whose button may rest before it drags to select.
const touchWidth = 60

// LongPressAt implements ui.LongPresser.
func (f *File) LongPressAt(_, y int) bool {
	if f.Editing() {
		return f.buf.compare == nil && f.width <= touchWidth
	}
	return f.commitOfLine(f.lineAt(y)) != nil
}
