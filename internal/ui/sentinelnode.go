package ui

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const sentinelDownload = "Download Node"

// sentinelNode is the row about Node: what runs the check, or how Crew can get it.
func sentinelNode(s *api.Sentinel) settingsItem {
	n := s.Node
	version := strings.TrimPrefix(clean(n.Version, false), "v")
	it := settingsItem{label: "Node", state: "found, version " + version, hint: "The check runs with it."}
	if n.Own {
		it.hint += " Crew downloaded it for itself, your system does not use it."
	}
	if n.Problem != "" {
		it.state = "not usable"
		if n.Path == "" {
			it.state = "not found"
		}
		it.hint = nodeHint(s)
	}
	switch d := n.Download; {
	case d != nil && d.Running:
		it.hint = downloading(d, n.Release)
		return it
	case d != nil:
		it.hint = clean(d.Problem, false)
	}
	if n.Release != nil && (n.Problem != "" || n.Download != nil) {
		it.controls = []settingsControl{{label: sentinelDownload,
			run: func(m *Model, p *settingsPage) { m.askDownload(p, false) }}}
	}
	return it
}

// nodeHint says why Node is not usable and what helps.
func nodeHint(s *api.Sentinel) string {
	then := "Install Node 22 or newer, then switch Sentinel on."
	if s.Enabled {
		then = "Every command is refused until Node 22 or newer works."
	}
	problem := clean(s.Node.Problem, false) + ". "
	switch {
	case s.Node.Release == nil:
		return problem + then
	case s.Node.Path != "":
		problem += "Crew can download Node, or you install it yourself."
	default:
		problem = "The check needs Node 22 or newer. Crew can download it, or you install it yourself."
	}
	if s.Enabled {
		problem += " Until then every command is refused."
	}
	return problem
}

func downloading(d *api.SentinelDownload, r *api.SentinelRelease) string {
	total := d.Total
	if total < 0 && r != nil {
		total = r.Size
	}
	return fmt.Sprintf("Downloading, %d of %d MB", api.Megabytes(d.Done), api.Megabytes(total))
}

// askDownload asks for the consent to download Node; protect goes on to switching Sentinel on.
func (m *Model) askDownload(p *settingsPage, protect bool) {
	r := p.sentinel.Node.Release
	m.askNodeDownload(p, r, "Sentinel needs Node 22 or newer", func(m *Model) { m.startDownload(p, r.Version, protect) })
}

// askNodeDownload says who needs Node and what downloading it does. On another machine Cancel is chosen at first.
func (m *Model) askNodeDownload(p *settingsPage, r *api.SentinelRelease, need string, accept func(*Model)) {
	p.note = ""
	host := r.URL
	if u, err := url.Parse(r.URL); err == nil {
		host = u.Host
	}
	text := fmt.Sprintf("%s, which this machine does not have. Crew downloads %d MB from %s, checks it and puts it "+
		"into %s. It needs no administrator, and nothing else on the system changes.",
		need, api.Megabytes(r.Size), clean(host, false), clean(r.Dir, false))
	d := &dialog{
		title: "Download Node " + clean(r.Version, false) + "?", lines: []string{text},
		buttons: []string{"Download", "Cancel"}, under: p, accept: accept,
	}
	if m.elsewhere() {
		d.at = 1
	}
	m.show(d)
}

// elsewhere reports that what the server does happens on another machine.
func (m *Model) elsewhere() bool { return m.machine.now.ID != machines.Own || m.side.Host != "" }

func (m *Model) startDownload(p *settingsPage, version string, protect bool) {
	p.thenProtect = protect
	request(m, api.MethodSentinelNodeDownload, api.SentinelNodeConsent{Version: version},
		func(d api.SentinelDownload, err error) { m.downloaded(p, d, err) })
}

// followDownload asks how the download stands until it has ended. The server waits before it answers.
func (m *Model) followDownload(p *settingsPage) {
	if p.following {
		return
	}
	p.following = true
	request(m, api.MethodSentinelNodeRead, nil, func(d api.SentinelDownload, err error) {
		p.following = false
		m.downloaded(p, d, err)
	})
}

func (m *Model) downloaded(p *settingsPage, d api.SentinelDownload, err error) {
	switch {
	case err != nil:
		p.thenProtect, p.install.then = false, ""
		p.say(look.LevelCritical, "", clean(why(err), false))
	case d.Running:
		p.install.download = &d
		if p.sentinel != nil {
			p.sentinel.Node.Download = &d
		}
		m.followDownload(p)
	default: // ended, the state says how
		if d.Problem != "" {
			p.thenProtect = false
		}
		if id := p.install.then; id != "" {
			p.install.then = ""
			m.installAfterNode(p, id, d.Problem)
			break
		}
		m.readSentinel(p, func() {
			// Another section chosen meanwhile has cleared it.
			if p.thenProtect && m.pop == overlay(p) {
				p.thenProtect = false
				m.askSentinel(p, true)
			}
		})
	}
	m.relayout()
}
