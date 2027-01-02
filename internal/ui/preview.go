package ui

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/browser"
	"github.com/castrowithcee/qatlas-kit/tui/icons"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/preview"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// PreviewHost is the part of Host for the preview in the browser.
type PreviewHost interface {
	// Preview shows a file in the browser of the user, or with safe without its scripts and the Internet. One preview
	// runs at a time. Previewing reports that one does, or starts, and StopPreview ends it.
	Preview(at api.FilesAt, safe bool)
	Previewing() bool
	StopPreview()
}

const (
	previewWidth = 64
	// forwardedPort is the same every time, so that the line for ~/.ssh/config is needed only once.
	forwardedPort = 8765

	stopPreview = "Stop preview"
	noPreview   = "No preview"
)

// previewState is the preview in the browser. It belongs to none of the machines and goes on while the user looks at
// another one.
type previewState struct {
	all       preview.Runner
	reachable func() error // fails where no browser can be shown
	address   *dialog      // the window with the newest address
	waits     bool         // until nothing else has the keyboard
}

func newPreviewState() previewState {
	return previewState{reachable: func() error { return browser.Reachable(browser.Options{}) }}
}

type previewMsg struct {
	preview.Result
	order preview.Order
}

// startPreview shows a file of a machine. o says how.
func (m *Model) startPreview(machine string, at api.FilesAt, o preview.Order) {
	from := transfer.Place{Machine: machine}
	if why := m.reach(&from); why != "" {
		if why == needsNewer(from.Name) {
			m.tellOutdated(from.Machine, "A preview")
			return
		}
		m.informOver(m.pop, noPreview, strings.TrimSuffix(why, " to copy files")+".")
		return
	}
	dir, name := path.Split(at.Path)
	at.Path = strings.TrimSuffix(dir, "/")
	o.From, o.Folder, o.File, o.Port = from, folderOf(at), name, m.previewPort()
	if m.previews.reachable() == nil {
		o.Show = m.open
	}
	answer := m.previews.all.Start(o)
	m.relayout() // for the globe in the status line
	m.later = append(m.later, func() tea.Msg { return previewMsg{<-answer, o} })
}

// previewPort is that of the settings, or else a free one where the browser is on this machine.
func (m *Model) previewPort() int {
	if set := m.side.PreviewPort; set != nil && set() != 0 {
		return set()
	}
	if m.previews.reachable() == nil {
		return 0
	}
	return forwardedPort
}

func (p previewMsg) fire(m *Model) {
	m.relayout() // the globe goes with a preview that did not start
	switch {
	case errors.Is(p.Err, preview.ErrReplaced):
	case errors.Is(p.Err, transfer.ErrOutdated) && m.free():
		m.tellOutdated(p.order.From.Machine, "A preview")
	case p.Err != nil:
		if why := previewProblem(p.Err, p.order); m.free() {
			m.informOver(nil, noPreview, why)
		} else { // the user has gone on
			m.hintRefused(noPreview + ": " + why)
		}
	case !p.Page.Live():
	case p.Shown && p.order.Safe:
		m.hintSay("Opened in the browser, without scripts and Internet")
	case p.Shown:
		m.hintSay("Opened in the browser")
	default:
		m.previews.address, m.previews.waits = addressWindow(p.Page, p.order), true
	}
}

// previewProblem says why there is no preview. Parts of it are untrusted.
func previewProblem(err error, o preview.Order) string {
	setting := ` Choose another one in the settings: Files, "Port for previews" (preview_port).`
	switch {
	case errors.Is(err, preview.ErrTaken):
		return fmt.Sprintf("Port %d is taken by another program or another window of qcrew.", o.Port) + setting
	case errors.Is(err, preview.ErrPort) && o.Port != 0:
		return fmt.Sprintf("Port %d cannot be used here.", o.Port) + setting
	case errors.Is(err, preview.ErrHidden):
		return "A preview shows no hidden files, nor files with special characters in their names."
	case errors.Is(err, transfer.ErrOutdated):
		return "qcrew on " + o.From.Name + " needs a newer version."
	case errors.Is(err, transfer.ErrLost): // its reason may be one of those below
		return "There is no connection to " + o.From.Name + "."
	case errors.Is(err, fs.ErrPermission):
		return "Your rights are not enough to read this file. A preview never uses sudo, because the file would go to the browser."
	case errors.Is(err, fs.ErrNotExist):
		return "This file is gone, or it is a link that leads out of its folder."
	}
	return "It did not start: " + clean(err.Error(), false)
}

// addressWindow shows where the preview is to those who sit at another computer. The address is a secret, so nothing
// else ever shows it. It works once: what is copied and what then shows are always unused.
func addressWindow(page *preview.Page, o preview.Order) *dialog {
	d := &dialog{title: "Preview in browser", width: previewWidth, stays: true,
		lost: func(*Model) bool { return !page.Live() }}
	if o.Safe {
		d.title = "Safe preview"
	}
	write := func() {
		d.ClearSelection()
		d.lines = []string{clean(o.File, false), "",
			"Open this address on your computer. It works once.", standOut + page.Address() + standOutEnd, "",
			"Needed once in ~/.ssh/config on your computer:", page.Forward()}
	}
	write()
	d.buttons = []string{"Close", stopPreview, "Copy line", "Copy address"}
	d.picks = []func(*Model){nil, (*Model).stopPreview,
		func(m *Model) { m.clip = page.Forward() },
		func(m *Model) {
			m.clip = page.Address()
			write()
		}}
	return d
}

// showAddress opens the window with the address as soon as nothing else has the keyboard but an older one.
func (m *Model) showAddress() {
	s := &m.previews
	if !s.waits {
		return
	}
	if d, ok := m.pop.(*dialog); m.free() || ok && d.stays {
		s.waits = false
		if !s.address.gone(m) {
			m.show(s.address)
		}
	}
}

func (m *Model) previewing() bool { return len(m.previews.all.Machines()) > 0 }

func (m *Model) stopPreview() {
	if m.previewing() {
		m.previews.all.Stop()
		m.hintSay("Preview stopped")
		m.relayout()
	}
}

// statusGlobe is the part of the status line that shows a preview and leads to its end.
func (m *Model) statusGlobe() statusPart {
	if !m.previewing() {
		return statusPart{}
	}
	label := " " + cmp.Or(m.iconStyles().Icon(icons.Globe), "Preview") + " "
	out := statusPart{action: statusPreview, spans: []span{{label, look.Current().Accent}}}
	out.at = Rect{Width: m.spansWidth(out.spans), Height: 1}
	return out
}

// previewTip says what the preview shows, never its address, which is a secret.
func (m *Model) previewTip() string {
	now, ok := m.previews.all.Current()
	if !ok {
		return ""
	}
	out := "Preview"
	if now.Safe {
		out = "Safe preview"
	}
	out += " in the browser runs: " + clean(now.File, false)
	if v, ok := m.viewOf(now.Machine); ok {
		out += " on " + clean(m.placeName(v), false)
	}
	return out
}

// previewMenu opens at the globe. A menu, so that a stray click ends nothing.
func (m *Model) previewMenu() {
	for _, p := range m.statusParts(m.layout().status) {
		if p.action == statusPreview {
			m.openMenu(p.at.X, p.at.Y, func(m *Model) bool { return !m.previewing() },
				[]entry{{label: stopPreview, run: (*Model).stopPreview}})
			return
		}
	}
}

// stopLostPreview ends a preview of a machine that was removed or switched off.
func (m *Model) stopLostPreview() {
	if slices.ContainsFunc(m.previews.all.Machines(), func(id string) bool { _, ok := m.viewOf(id); return !ok }) {
		m.stopPreview()
	}
}

// previewCommands let the user end the preview from wherever they are.
func (m *Model) previewCommands(s commandScope) []command {
	if !m.previewing() || slices.ContainsFunc(s.actions, func(c command) bool { return c.name == stopPreview }) {
		return nil
	}
	return []command{{id: "preview:stop", name: stopPreview, desc: "End the preview in the browser",
		run: (*Model).stopPreview}}
}

// Preview implements Host.
func (h areaHost) Preview(at api.FilesAt, safe bool) {
	if !h.gone() {
		h.m.startPreview(h.view().ID, at, preview.Order{Safe: safe})
	}
}

// Previewing implements Host.
func (h areaHost) Previewing() bool { return !h.gone() && h.m.previewing() }

// StopPreview implements Host.
func (h areaHost) StopPreview() {
	if !h.gone() {
		h.m.stopPreview()
	}
}
