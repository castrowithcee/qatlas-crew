package files

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The keys of the actions of an open file that are not those of its view or editor.
const (
	barCopyPath   = "c"
	barInsertPath = "i"
	barUseSudo    = "u"

	barCompare   = "ctrl+t"
	barOverwrite = "ctrl+o"
	barReload    = "ctrl+r"
	barCreate    = "ctrl+n"
	barDiscard   = "ctrl+d"
)

// headButtons are the actions at the top right: only what applies now.
func (f *File) headButtons() (out []look.Action) {
	if f.Editing() {
		return f.secretButtons() // the others are below
	}
	if f.editable() {
		out = append(out, look.Action{Key: "e", Label: "Edit"})
	}
	if f.needsSudo() {
		out = append(out, look.Action{Key: barUseSudo, Label: "Use sudo"})
	}
	out = append(out, f.previewButtons()...)
	return f.sudoButtons(append(out, look.Action{Key: barCopyPath, Label: "Copy path"},
		look.Action{Key: barInsertPath, Label: "Insert path"}))
}

// footButtons confirm and cancel, at the bottom right. The main one is Active.
func (f *File) footButtons() []look.Action {
	switch {
	case f.Editing():
		return append(f.sudoButtons(nil), f.buf.footButtons()...) // Save stays at the right end
	case f.searching():
		return confirm("Find")
	}
	return nil
}

func (b *buffer) footButtons() []look.Action {
	out := b.conflictButtons()
	if b.compare != nil {
		return append(out, look.Action{Key: "esc", Label: "Back"})
	}
	return append(out, look.Action{Key: "esc", Label: "Cancel"}, look.Action{Key: "ctrl+s", Label: "Save", Active: true})
}

// conflictButtons offer what can be done while the file is not the one edited.
func (b *buffer) conflictButtons() []look.Action {
	switch {
	case b.gone:
		return []look.Action{{Key: barCreate, Label: "Create again"}, {Key: barDiscard, Label: "Discard"}}
	case b.disk != nil:
		out := []look.Action{{Key: barOverwrite, Label: "Overwrite"}, {Key: barReload, Label: "Load file"}}
		if b.compare == nil {
			out = append([]look.Action{{Key: barCompare, Label: "Compare"}}, out...)
		}
		return out
	}
	return nil
}

func (f *File) buttons() []look.Action { return slices.Concat(f.headButtons(), f.footButtons()) }

// Actions implements ui.ActionLister.
func (f *File) Actions() []look.Action {
	out := f.buttons()
	if !f.Editing() && canPreview(f.path) { // above the file there is one button for the preview
		out = append(out, look.Action{ID: doSafePreview, Label: previewLabels[doSafePreview]})
	}
	return f.described(out)
}

// MenuEntries implements ui.ActionLister.
func (f *File) MenuEntries() []ui.MenuEntry { return nil }

// Typing implements ui.ActionLister.
func (f *File) Typing() bool { return f.Editing() || f.searching() }

// do runs an action that has no key.
func (f *File) do(id string) bool {
	switch {
	case f.Editing() && id == doGenerate:
		f.generate(f.buf)
	case f.Editing() && id == doFill:
		f.fillValues(f.buf)
	case previewLabels[id] == "":
		return false
	case id == doStopPreview:
		f.host.StopPreview()
	default:
		f.host.Preview(f.at(), id == doSafePreview)
	}
	return true
}

func (f *File) previewButtons() (out []look.Action) {
	if canPreview(f.path) {
		out = append(out, look.Action{ID: doPreview, Label: previewLabels[doPreview]})
	}
	if f.host != nil && f.host.Previewing() {
		out = append(out, look.Action{ID: doStopPreview, Label: previewLabels[doStopPreview]})
	}
	return out
}

// withPath copies the path of the file, or inserts it into the terminal used last.
func (f *File) withPath(insert bool) {
	at := f.at()
	at.Space = f.space
	if !insert {
		f.host.CopyPaths([]api.FilesAt{at})
		return
	}
	// The second choice is to insert, which is only there for a pane of the same machine.
	if choices := f.host.PathChoices(at); len(choices) > 1 {
		f.host.Run(choices[1])
	}
}

// hasText implements textArea.
func (f *File) hasText() bool { return !f.Editing() && f.doc.view != nil }

// scrollRow implements textArea.
func (f *File) scrollRow(step int) {
	key := keyDown
	if step < 0 {
		key = keyUp
	}
	f.doc.view.Act(key)
}
