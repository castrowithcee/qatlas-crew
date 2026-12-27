package files

import (
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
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

func (a *Area) previewOp(msg opMsg) {
	if msg.what == doStopPreview {
		a.host.StopPreview()
		return
	}
	a.host.Preview(msg.t.at(), msg.what == doSafePreview)
}
