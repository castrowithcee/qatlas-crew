package ui

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	putLabel = "Put in a terminal"
	// putSettle is how long a new shell may stay blank before it is asked anyway,
	// putPatience how long it may take to accept the text, putAgain the pause between tries.
	putSettle   = 2 * time.Second
	putPatience = 10 * time.Second
	putAgain    = 100 * time.Millisecond
)

// putting is a text on its way into a free terminal. It stays with the machine
// it was selected on, whatever shows meanwhile.
type putting struct {
	at    *client.Client
	text  string
	pane  state.ID // the new terminal, once there is one
	since time.Time
}

type putRetry struct{ p *putting }

func (r putRetry) fire(m *Model) { m.putIntoNew(r.p) }

// canPut reports that a pane has text for another terminal: a selection, or what
// its program copied last where it selects by itself.
func (m *Model) canPut(pane state.ID) bool {
	marked := m.mark.pane == pane && (m.mark.text == nil || *m.mark.text != "")
	return pane != "" && (marked || m.texts.program.in(m.client.Client, pane) != "")
}

// putEntries is the entry of the menu of a pane, if there is something to put.
func (m *Model) putEntries(pane state.ID) []entry {
	if !m.canPut(pane) {
		return nil
	}
	return []entry{{label: putLabel, run: func(m *Model) { m.putInTerminal(pane) }, key: m.boundKey(actPutTerminal, 0)}}
}

// putInTerminal puts the text of a pane into a terminal of its space where no
// program runs, or into a new tab. It is never sent.
func (m *Model) putInTerminal(from state.ID) {
	at := m.client.Client
	switch {
	case !m.canPut(from):
		m.clearSelection()
		m.hintRefused("Select text in a terminal first")
	case !at.Can(proto.CapPasteAtPrompt):
		m.clearSelection()
		m.tellOutdated(m.machine.now.ID, "Putting text in a terminal")
	case m.mark.pane == from && m.mark.text != nil && *m.mark.text != "":
		text := *m.mark.text
		m.clearSelection()
		m.putText(at, from, text)
	case m.mark.pane == from && m.mark.text == nil:
		m.selectedText(from, func(text string) { m.putText(at, from, text) })
		m.clearSelection()
	default:
		m.clearSelection()
		m.putCopied(at, from)
	}
}

// putCopied takes what the program copied, unless the clipboard says that
// something else was copied since.
func (m *Model) putCopied(at *client.Client, from state.ID) {
	copied, read := unixLines(m.texts.program.in(at, from)), m.texts.reader()
	m.later = append(m.later, func() tea.Msg { return putClip{at, from, copied, read()} })
}

type putClip struct {
	at           *client.Client
	from         state.ID
	copied, text string // by the program, and on the clipboard
}

func (c putClip) fire(m *Model) {
	if text := unixLines(c.text); text != "" && text != c.copied {
		m.hintRefused("Something else was copied meanwhile, select the text again")
		return
	}
	m.putText(c.at, c.from, c.copied)
}

var lineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\v", "\n", "\f", "\n",
	"\u0085", "\n", "\u2028", "\n", "\u2029", "\n")

// commandText makes output of another program safe to put at a prompt: no control
// characters, and no line break or tab that would act as a key on a single line.
func commandText(raw string) string {
	text := strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, lineBreaks.Replace(raw))
	text = strings.TrimRight(text, " \t\n")
	for {
		first, rest, more := strings.Cut(text, "\n")
		if !more || strings.TrimSpace(first) != "" {
			break
		}
		text = rest
	}
	if strings.Contains(text, "\n") {
		return text
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "\t", " "))
	return strings.TrimPrefix(text, "$ ") // a prompt shown in front of the command
}

func (m *Model) putText(at *client.Client, from state.ID, raw string) {
	text := commandText(raw)
	sp, tab := at.Home(from)
	switch {
	case tab == nil:
		m.hintRefused("The pane has ended, nothing was put in")
	case text == "":
		m.hintRefused("There is no text to put in")
	case len(text) > pasteChunk:
		m.hintRefused("Not put in: the text is too long")
	default:
		m.putIntoFree(&putting{at: at, text: text}, from, freeTerminals(at, sp, tab))
	}
}

// freeTerminals are those of the space of from that may be free, those in its
// folder first and itself before all. Only the server knows which shell waits.
func freeTerminals(c *client.Client, sp *state.Space, from *state.Tab) []state.ID {
	dir := c.Pane(from.Pane.ID).Dir
	var here, elsewhere []state.ID
	for _, t := range sp.Tabs {
		id := t.Pane.ID
		info := c.Pane(id)
		switch {
		case t.Kind != state.KindTerminal || t.Group != from.Group || info.Status != api.StatusRunning || info.Agent != "":
		case id == from.Pane.ID:
			here = slices.Insert(here, 0, id)
		case dir != "" && info.Dir == dir:
			here = append(here, id)
		default:
			elsewhere = append(elsewhere, id)
		}
	}
	return append(here, elsewhere...)
}

// paste asks the server to put the text into pane, which it refuses unless a
// shell waits there.
func (p *putting) paste(pane state.ID, done func(error)) {
	req := api.PanePaste{Pane: pane, Text: p.text, NeedBracketed: true, NeedPrompt: true}
	p.at.Call(api.MethodPanePaste, req, func(_ json.RawMessage, err error) { done(err) })
}

// putIntoFree tries the candidates in turn and opens a tab if none takes the text.
func (m *Model) putIntoFree(p *putting, from state.ID, candidates []state.ID) {
	if len(candidates) == 0 {
		m.putIntoTab(p, from)
		return
	}
	pane := candidates[0]
	p.paste(pane, func(err error) {
		var refused *proto.Error
		switch {
		case err == nil:
			if p.at == m.client.Client {
				m.goToPane(pane)
			}
			m.putDone(pane)
		case errors.As(err, &refused):
			m.putIntoFree(p, from, candidates[1:])
		default:
			m.hintRefused("Not put in: " + reasonOf(err))
		}
	})
}

// putIntoTab opens a terminal in the folder of from.
func (m *Model) putIntoTab(p *putting, from state.ID) {
	sp, tab := p.at.Home(from)
	if tab == nil {
		m.hintRefused("The pane has ended, nothing was put in")
		return
	}
	req := api.TabCreate{Space: sp.ID, Group: tab.Group, Focus: true, Launch: api.Launch{Dir: p.at.Pane(from).Dir}}
	if len(sp.Stacks()) > 1 {
		req.Stack = tab.Stack
	}
	p.at.ActFor(api.MethodTabCreate, req, func(res json.RawMessage, err error) {
		var out api.Created
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		if err != nil {
			m.hintRefused("Not put in: " + reasonOf(err))
			return
		}
		p.pane, p.since = out.Pane, m.now()
		m.putIntoNew(p)
	})
}

// putIntoNew waits for the shell of a new tab: until it shows something, then
// until it takes the text.
func (m *Model) putIntoNew(p *putting) {
	waited := m.now().Sub(p.since)
	if s := p.at.Screen(p.pane); waited < putSettle && (s == nil || !slices.ContainsFunc(s.Cells, inked)) {
		m.wait(putAgain, putRetry{p})
		return
	}
	p.paste(p.pane, func(err error) {
		var refused *proto.Error
		switch {
		case err == nil:
			m.putDone(p.pane)
		case errors.As(err, &refused) && m.now().Sub(p.since) < putPatience:
			m.wait(putAgain, putRetry{p})
		default:
			m.hintRefused("Not put in: " + reasonOf(err))
		}
	})
}

func inked(c proto.Cell) bool { return c.Text != "" && c.Text != " " }

func (m *Model) putDone(pane state.ID) {
	m.noteTyped(pane)
	m.hintSay("Put in, not sent")
}
