package ui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The offer below the list to turn on the snippets of Qatlas.
const (
	offerText  = "Qatlas has some useful ones too."
	offerOn    = "Turn them on"
	offerClose = "×"

	offerLinkOn, offerLinkClose = "on", "close"
)

// offered reports that the source of Qatlas is off.
func offered(entries []snippetsync.Entry) bool {
	name := providedSources[0].Name
	return !slices.ContainsFunc(entries, func(e snippetsync.Entry) bool {
		return strings.EqualFold(e.Name, name) && !e.Disabled
	})
}

// offerRows are the lines of the offer, in two if one is too narrow.
func (m *Model) offerRows(width int) []listRow {
	quiet, link := look.Current().Quiet, look.Current().Accent
	first := []span{{" " + offerText + " ", quiet}}
	at := m.method.StringWidth(first[0].text)
	second := []span{{offerOn, link}, {"  ", quiet}, {offerClose, quiet}}
	links := func(x int) []rowLink {
		on := m.method.StringWidth(offerOn)
		return []rowLink{{x: x, width: on, name: offerLinkOn, offer: true, label: offerOn, tip: "Show the snippets that Qatlas provides"},
			{x: x + on + 2, width: 1, name: offerLinkClose, offer: true, label: "Close", tip: "Do not offer this again"}}
	}
	if at+m.method.StringWidth(offerOn)+3 <= width {
		return []listRow{{}, {spans: append(first, second...), links: links(at)}}
	}
	return []listRow{{}, {spans: first}, {spans: append([]span{{" ", quiet}}, second...), links: links(1)}}
}

// takeOffer turns the source of Qatlas on, or closes the offer for good.
func (m *Model) takeOffer(w *snippetWindow, link string) {
	if link == offerLinkClose {
		m.side.SnippetOfferClosed = true
		m.side.save()
		m.relayout()
		return
	}
	manager, err := m.snippetManager()
	if err != nil {
		m.hintRefused("Not turned on: " + err.Error())
		return
	}
	m.later = append(m.later, func() tea.Msg {
		// How it went stands in the settings.
		_, _ = manager.SetEnabled(context.Background(), providedSources[0].Name, true)
		return offeredMsg{w}
	})
}

type offeredMsg struct{ window *snippetWindow }

func (o offeredMsg) fire(m *Model) {
	m.sources.stale = true
	if m.watched == o.window {
		m.later = append(m.later, m.lookAtSnippets(o.window, true))
	}
	m.syncSnippetsSoon()
}
