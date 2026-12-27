package ui

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/snippets"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// snippetProblem is why a snippet cannot be used in a pane, "" for none.
func snippetProblem(sn snippets.Snippet) string {
	need, err := sn.Needs()
	if err == nil && sn.KindOf() == snippets.KindCommand {
		err = snippets.CheckTyped(sn.ShellOf(), sn.Command)
	}
	switch {
	case err != nil:
		return err.Error()
	case need.List:
		return "{} stands for chosen files, which a pane does not have"
	case len(need.Scripts) > 0:
		return "it refers to a script, which Crew cannot use yet"
	}
	return ""
}

// snippetLine is what goes into the pane: a text takes the values as they are,
// a command quoted. Line breaks at the end are dropped.
func snippetLine(sn snippets.Snippet, values map[string]string) (string, error) {
	out, err := snippetText(sn, values)
	return strings.TrimRight(out, "\n"), err
}

// snippetText is snippetLine with the line breaks at its end.
func snippetText(sn snippets.Snippet, values map[string]string) (string, error) {
	if sn.KindOf() == snippets.KindText {
		return snippets.Text(sn.Command, snippets.Values{Named: values})
	}
	out, _, err := snippets.LineFor(sn.ShellOf(), sn.Command, snippets.Values{Named: values})
	return out, err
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

// snippetUse is a snippet on its way into a pane or a prompt.
type snippetUse struct {
	pane   state.ID
	prompt *promptWindow // nil for the terminal of the pane
	sn     snippets.Snippet
	values map[string]string
	run    bool
}

// useSnippet shows the page of the values of a snippet that has some, then asks
// whether to run it if it wants that, and puts it into the prompt that is being
// written, else into the pane.
func (m *Model) useSnippet(b snippetBook, e snippetEntry, run bool) {
	// The window would cover the hint.
	m.closePopup()
	if why := snippetProblem(e.Snippet); why != "" {
		m.hintRefused("Not possible: " + why)
		return
	}
	need, _ := e.Needs()
	w := m.prompt()
	u := snippetUse{b.pane, w, e.Snippet, map[string]string{}, run && w == nil}
	if len(need.Names) == 0 {
		m.finishSnippet(u)
		return
	}
	m.show(newSnippetFill(u, e.key(), need.Names))
}

func (m *Model) finishSnippet(u snippetUse) {
	if u.sn.KindOf() == snippets.KindCommand {
		if why := valueProblem(m.client.Pane(u.pane).Program, u.values); why != "" {
			m.hintRefused("Not possible: " + why)
			return
		}
	}
	line, err := snippetLine(u.sn, u.values)
	if err != nil {
		m.hintRefused("Not possible: " + err.Error())
		return
	}
	if u.prompt != nil {
		m.snippetToPrompt(u.prompt, line)
		return
	}
	if !u.run || !u.sn.Confirm {
		m.sendSnippet(u.pane, line, u.run)
		return
	}
	m.show(&dialog{title: "Run " + clean(u.sn.Name, false) + "?", lines: strings.Split(clean(line, true), "\n"),
		buttons: []string{"Run", "Cancel"}, accept: func(m *Model) { m.sendSnippet(u.pane, line, true) }})
}

func (m *Model) snippetToPrompt(w *promptWindow, line string) {
	switch {
	case !slices.Contains(m.prompts, w):
		m.hintRefused("The prompt was closed, nothing was put in")
	case w.editor == nil || w.writing:
		m.hintRefused("The prompt takes no text now, nothing was put in")
	default:
		m.promptPaste(w, snippetValue(line))
	}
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
