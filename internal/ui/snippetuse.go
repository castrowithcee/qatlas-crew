package ui

import (
	"encoding/json"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/snippets"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

// snippetProblem is why a snippet cannot be used in a pane, "" for none.
func snippetProblem(sn snippets.Snippet) string {
	_, list, err := snippets.PlaceholdersFor(sn.ShellOf(), sn.Command)
	switch {
	case err != nil:
		return err.Error()
	case list:
		return "{} stands for chosen files, which a pane does not have"
	}
	return ""
}

// valueProblem is why the shell in front would not keep a value apart from the
// command, although it is quoted as the kit does for sh.
func valueProblem(program string, values map[string]string) string {
	for _, v := range values {
		switch programKey(program) {
		case "cmd":
			return "cmd.exe cannot keep a value apart from the command"
		case "fish":
			// fish reads a backslash in single quotes as an escape.
			if strings.Contains(v, `\`) {
				return "fish cannot keep a value with a backslash apart from the command"
			}
		}
	}
	return ""
}

// snippetValue drops what could end a paste or act as a key.
func snippetValue(text string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
}

// useSnippet asks for the values of a snippet, then whether to run it if it
// wants that, and puts it into the pane.
func (m *Model) useSnippet(b snippetBook, sn snippets.Snippet, run bool) {
	// The window would cover the hint.
	m.closePopup()
	if why := snippetProblem(sn); why != "" {
		m.hintRefused("Not possible: " + why)
		return
	}
	names, _, _ := snippets.PlaceholdersFor(sn.ShellOf(), sn.Command)
	m.askSnippetValue(b.pane, sn, names, map[string]string{}, run)
}

func (m *Model) askSnippetValue(pane state.ID, sn snippets.Snippet, names []string, values map[string]string, run bool) {
	if len(names) == 0 {
		m.finishSnippet(pane, sn, values, run)
		return
	}
	verb := "Insert"
	if run {
		verb = "Run"
	}
	in := &renaming{Line: line.Line{Breaks: true}}
	m.show(&dialog{title: clean(sn.Name, false), lines: []string{clean(names[0], false)}, input: in,
		buttons: []string{verb, "Cancel"}, accept: func(m *Model) {
			values[names[0]] = snippetValue(in.String())
			m.askSnippetValue(pane, sn, names[1:], values, run)
		}})
}

func (m *Model) finishSnippet(pane state.ID, sn snippets.Snippet, values map[string]string, run bool) {
	if why := valueProblem(m.client.Pane(pane).Program, values); why != "" {
		m.hintRefused("Not possible: " + why)
		return
	}
	line, _, err := snippets.LineFor(sn.ShellOf(), sn.Command, snippets.Values{Named: values})
	if err != nil {
		m.hintRefused("Not possible: " + err.Error())
		return
	}
	if !run || !sn.Confirm {
		m.sendSnippet(pane, line, run)
		return
	}
	m.show(&dialog{title: "Run " + clean(sn.Name, false) + "?", lines: strings.Split(clean(line, true), "\n"),
		buttons: []string{"Run", "Cancel"}, accept: func(m *Model) { m.sendSnippet(pane, line, true) }})
}

// sendSnippet pastes line into the pane and, to run it, presses enter once the
// paste is through.
func (m *Model) sendSnippet(pane state.ID, line string, run bool) {
	_, tab := m.paneByID(pane)
	guard := m.client.Can(proto.CapPasteGuard)
	switch {
	case tab == nil:
		m.hintRefused("The pane has ended, nothing was put in")
		return
	case len(line) > pasteChunk:
		m.hintRefused("Not inserted: the text is too long")
		return
	case !guard && strings.ContainsFunc(line, unicode.IsControl):
		m.hintRefused("Not inserted: the running session is too old for line breaks")
		return
	}
	m.toTerminal()
	m.focusPane(pane)
	req := api.PanePaste{Pane: pane, Text: line, NeedBracketed: guard}
	m.client.Call(api.MethodPanePaste, req, func(_ json.RawMessage, err error) {
		switch {
		case err != nil:
			m.hintRefused("Not inserted: " + reasonOf(err))
		case !run:
			m.hintSay("Put in, not sent")
		default:
			enter := api.PaneKey{Pane: pane, Key: api.Key{Code: api.KeyEnter}}
			m.client.Call(api.MethodPaneKey, enter, func(_ json.RawMessage, err error) {
				if err != nil {
					m.hintRefused("Put in, not sent: " + reasonOf(err))
				}
			})
		}
	})
}
