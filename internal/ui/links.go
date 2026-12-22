package ui

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/browser"
)

// linkPress is a Ctrl+click that waits to learn whether there is a link. What
// the button does meanwhile is kept.
type linkPress struct{ events []Event }

// askLink takes a Ctrl+press on a pane. A link there is opened, and the press
// reaches neither the program nor a selection.
func (m *Model) askLink(ev Event) bool {
	if ev.Kind != Press || ev.Button != Left || ev.Mods&api.ModCtrl == 0 {
		return false
	}
	s, ok := m.router.at(ev.X, ev.Y)
	t := m.targets[s.ID]
	if !ok || t.kind != onScreen || t.tile.screen == nil {
		return false
	}
	p := &linkPress{events: []Event{ev}}
	m.link = p
	at := cell(t.tile, ev.X-t.tile.inner.X, ev.Y-t.tile.inner.Y)
	m.client.Call(api.MethodPaneLink, at, func(res json.RawMessage, err error) {
		if m.link != p {
			return
		}
		m.link = nil
		var out api.Link
		if err == nil && json.Unmarshal(res, &out) == nil && browser.Valid(out.URL) {
			m.follow(out.URL)
			return
		}
		for _, held := range p.events {
			m.route(held)
		}
	})
	return true
}

// follow opens an address. Where no browser can be shown, it is copied.
func (m *Model) follow(url string) {
	if err := m.open(url); err != nil {
		m.clip = url
	}
}
