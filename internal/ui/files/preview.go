package files

import (
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The actions of the preview, which have no key. They name their buttons and their entries in the menu.
const (
	doPreview     = "preview"
	doSafePreview = "safe preview"
	doStopPreview = "stop preview"
)

var previewLabels = map[string]string{
	doPreview: "Preview in browser", doSafePreview: "Safe preview", doStopPreview: "Stop preview",
}

// previewable are the ends of the names of what a browser shows as a page.
var previewable = strings.Fields(".html .htm .svg .pdf .png .jpg .jpeg .gif .webp .avif .bmp .ico")

func canPreview(name string) bool {
	return slices.Contains(previewable, strings.ToLower(path.Ext(name)))
}

// previewChoices are the entries of the menu for t.
func (a *Area) previewChoices(t target) (out []ui.Choice) {
	add := func(what string) { out = append(out, ui.Choice{Label: previewLabels[what], Msg: opMsg{t, what}}) }
	if (t.kind == api.FileKindFile || t.kind == api.FileKindLink) && canPreview(t.name) {
		add(doPreview)
		add(doSafePreview)
	}
	if a.host.Previewing() {
		add(doStopPreview)
	}
	return out
}

// fileButtons are the actions of the open file, those of the preview before the ones about its path.
func (a *Area) fileButtons(d *document) []look.Action {
	out := d.headButtons()
	at := slices.IndexFunc(out, func(b look.Action) bool { return b.Key == barCopyPath })
	if at < 0 || a.host == nil {
		return out
	}
	var more []look.Action
	if canPreview(d.path) {
		more = append(more, look.Action{ID: doPreview, Label: previewLabels[doPreview]})
	}
	if a.host.Previewing() {
		more = append(more, look.Action{ID: doStopPreview, Label: previewLabels[doStopPreview]})
	}
	return slices.Insert(out, at, more...)
}

// safeAction is in the list of actions only: over the open file there is one button for the preview.
func (a *Area) safeAction() []look.Action {
	if p := a.at; p == nil || p.edit != nil || p.file == nil || p.file.root == "" || !canPreview(p.file.path) {
		return nil
	}
	return []look.Action{{ID: doSafePreview, Label: previewLabels[doSafePreview]}}
}

// previewOpen does an action of the preview for the open file, and reports whether id is one.
func (a *Area) previewOpen(id string) bool {
	if previewLabels[id] == "" {
		return false
	}
	if p := a.at; id == doStopPreview {
		a.host.StopPreview()
	} else if p != nil && p.file != nil {
		a.host.Preview(api.FilesAt{Root: p.file.root, Path: p.file.path}, id == doSafePreview)
	}
	return true
}

func (a *Area) previewOp(msg opMsg) {
	if msg.what == doStopPreview {
		a.host.StopPreview()
		return
	}
	a.host.Preview(msg.t.at(), msg.what == doSafePreview)
}
