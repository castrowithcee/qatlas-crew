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
func (f *File) headButtons() []look.Action {
	return append(f.stopButtons(), f.fileButtons()...)
}

func (f *File) fileButtons() (out []look.Action) {
	if f.Editing() {
		return append(f.viewButtons(), f.secretButtons()...) // the others are below
	}
	if f.older() {
		return f.blameButtons([]look.Action{{Key: barCopyPath, Label: "Copy path"}})
	}
	if f.editable() {
		out = append(out, look.Action{Key: "e", Label: "Edit"})
	}
	out = append(append(f.doc.loadButtons(), out...), f.viewButtons()...)
	if f.needsSudo() {
		out = append(out, look.Action{Key: barUseSudo, Label: "Use sudo"})
	}
	if f.doc.content.ReadOnly {
		return f.sudoButtons(append(out, look.Action{Key: barCopyPath, Label: "Copy path"}))
	}
	out = f.blameButtons(out)
	out = append(out, f.previewButtons()...)
	out = append(out, look.Action{Key: barCopyPath, Label: "Copy path"})
	if f.space != "" {
		out = append(out, look.Action{Key: barInsertPath, Label: "Insert path"})
	}
	return f.sudoButtons(out)
}

// viewButtons switch between the formatted text and its source.
func (f *File) viewButtons() []look.Action {
	can := f.formattable()
	if f.Editing() {
		can = f.buf.formattable && f.buf.compare == nil
	}
	switch {
	case !can:
		return nil
	case f.Markdown.MarkdownSource():
		return []look.Action{{ID: doFormatted, Label: viewLabels[doFormatted]}}
	}
	return []look.Action{{ID: doSource, Label: viewLabels[doSource]}}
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
	if f.doc.content.ReadOnly {
		return f.described(out)
	}
	if !f.Editing() && canPreview(f.path) { // above the file there is one button for the preview
		out = append(out, look.Action{ID: doSafePreview, Label: previewLabels[doSafePreview]})
	}
	if f.blame == nil && !f.Editing() && f.doc.view != nil && !f.client.Blames() {
		out = append(out, look.Action{ID: doBlame, Label: "Blame"}) // which offers the update
	}
	return f.described(append(out, f.mediaActions()...))
}

// blameButtons adds what turns the commits of the lines on and off.
func (f *File) blameButtons(out []look.Action) []look.Action {
	switch {
	case f.blame == nil:
		if f.doc.view != nil && f.client.Blames() {
			out = append(out, look.Action{ID: doBlame, Label: "Blame"})
		}
		return out
	case f.loading():
		out = append(out, look.Action{ID: doStopBlame, Label: "Stop"})
	}
	if f.older() {
		out = append(out, look.Action{ID: doNewer, Label: "Newer version"})
	}
	return append(out, look.Action{ID: doHideBlame, Label: "Hide blame"})
}

// MenuEntries implements ui.ActionLister.
func (f *File) MenuEntries() []ui.MenuEntry { return nil }

// Typing implements ui.ActionLister.
func (f *File) Typing() bool { return f.Editing() || f.searching() }

// do runs an action that has no key.
func (f *File) do(id string) bool {
	if f.doPicture(id) {
		return true
	}
	switch id {
	case doEndSudo:
		f.stopSudo()
		return true
	case doStop, doUpdate:
		f.doLoading(id)
		return true
	case doSource, doFormatted:
		f.Markdown.SetMarkdownSource(id == doSource)
		return true
	case doBlame:
		if !f.client.Blames() {
			f.host.Outdated("Blame")
			return true
		}
		f.startBlame()
		return true
	case doHideBlame:
		f.endBlame()
		return true
	case doNewer:
		f.newer()
		return true
	case doStopBlame:
		f.stopBlame()
		return true
	}
	return f.doElse(id)
}

// doElse is do for what depends on the editor or goes to the preview.
func (f *File) doElse(id string) bool {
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
	if canPreview(f.path) || f.showsMedia() {
		out = append(out, look.Action{ID: doPreview, Label: previewLabels[doPreview]})
	}
	if f.host != nil && f.host.Previewing() {
		out = append(out, look.Action{ID: doStopPreview, Label: previewLabels[doStopPreview]})
	}
	return out
}

// withPath copies the path of the file, or inserts it into the terminal used last.
func (f *File) withPath(insert bool) {
	if insert && f.doc.content.ReadOnly {
		f.doc.note = archiveNote // a terminal cannot go there
		return
	}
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
func (f *File) hasText() bool { return !f.Editing() && f.shownDoc().view != nil }

// scrollRow implements textArea.
func (f *File) scrollRow(step int) {
	key := keyDown
	if step < 0 {
		key = keyUp
	}
	f.reader().Act(key)
}
