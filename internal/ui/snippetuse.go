package ui

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"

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
	}
	return ""
}

// snippetLine is what goes into the pane: a text takes the values as they are,
// a command quoted. Line breaks at the end are dropped.
func snippetLine(sn snippets.Snippet, values snippets.Values) (string, error) {
	out, err := snippetText(sn, values)
	return strings.TrimRight(out, "\n"), err
}

// snippetText is snippetLine with the line breaks at its end.
func snippetText(sn snippets.Snippet, values snippets.Values) (string, error) {
	if sn.KindOf() == snippets.KindText {
		return snippets.Text(sn.Command, values)
	}
	out, _, err := snippets.LineFor(sn.ShellOf(), sn.Command, values)
	return out, err
}

// fishProblem is why fish would end a quote elsewhere than sh does, by which the line is quoted: in single quotes it
// reads \' as an apostrophe.
func fishProblem(program, command string) string {
	if programKey(program) == "fish" && strings.Contains(command, `\'`) {
		return `fish reads \' in another way than the quoting of the values expects`
	}
	return ""
}

// several reports whether sn is a command of several lines, in which the kit quotes values in another way for sh.
func several(sn snippets.Snippet) bool {
	return sn.KindOf() == snippets.KindCommand && sn.ShellOf() != snippets.ShellPowerShell &&
		strings.ContainsAny(sn.Command, "\n\r")
}

// escapes reports whether the kit quotes v in $' ', which fish and dash do not read.
func escapes(v string, several bool) bool {
	return strings.Contains(v, "\n") || several && strings.ContainsFunc(v, func(r rune) bool {
		return r >= unicode.MaxASCII || !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_'
	})
}

// valueProblem is why the shell in front would not keep a value apart from the
// command, although it is quoted as the kit does for sh.
func (u snippetUse) valueProblem(program string, values map[string]string) string {
	key := programKey(program)
	for name, v := range values {
		switch key {
		case "cmd":
			return "cmd.exe cannot keep a value apart from the command"
		case "nu", "elvish", "xonsh", "csh", "tcsh":
			if strings.HasPrefix(name, scriptWord) && plainPath(key, v) && !escapes(v, several(u.sn)) {
				continue
			}
			return key + " reads quotes in another way than sh and could run a value as a command"
		case "fish":
			// fish reads a backslash in single quotes as an escape.
			if strings.Contains(v, `\`) {
				return "fish cannot keep a value with a backslash apart from the command"
			}
		}
		if why := u.unreadQuotes(key, v); why != "" {
			return why
		}
	}
	return ""
}

// unreadQuotes is why shell does not read the quotes that v gets, "" if it does or is none of those known for it.
func (u snippetUse) unreadQuotes(shell, v string) string {
	if !escapes(v, several(u.sn)) {
		return ""
	}
	switch shell {
	case "fish", "dash":
	case "sh":
		// It is bash on macOS and Windows, but dash on many a Linux.
		if u.system == snippets.OSMacOS || u.system == snippets.OSWindows {
			return ""
		}
		shell = "sh may be dash here, which"
	default:
		return ""
	}
	if strings.Contains(v, "\n") {
		return shell + " does not read the quotes that a value with a line break needs"
	}
	return shell + " does not read the quotes that this value needs in a command of several lines"
}

// plainPath says whether shell, which reads quotes in another way than sh, takes path in single quotes as it is.
func plainPath(shell, path string) bool {
	return !strings.ContainsFunc(path, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" /._-+,@:~", r) &&
			(r != '\\' || shell == "xonsh") // xonsh reads escapes in quotes
	})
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
	list   *snippetlist.List // that listed is from
	listed snippetlist.Entry
	key    string // of the row in the list
	from   string // the name of its source
	// program is in front in the pane, shell and system are what the line of a
	// script is for, see snippetBook.
	program, shell, system string
	// contents is what the source of the snippet holds, files where the scripts
	// it runs lie.
	contents snippets.Contents
	files    map[string]string
}

// used makes the snippet the one used last. A failure costs only that place.
func (u snippetUse) used() { _ = u.list.Used(u.listed) }

// useSnippet shows the page of the values of a snippet that has some, and puts
// it into the prompt that is being written, else into the pane, to run it after
// the question the list wants.
func (m *Model) useSnippet(b snippetBook, e snippetEntry, run bool) {
	// The window would cover the hint.
	m.closePopup()
	if len(b.lost(e)) > 0 {
		if b.canWrite(e.source) {
			m.editSnippet(b, &e) // which asks for the script that it is now
		} else {
			m.hintRefused("Not possible: a script of this snippet is missing in " + clean(b.label(e.source), false))
		}
		return
	}
	b.program = m.client.Pane(b.pane).Program // as of now, not as the list was opened
	if why := b.problem(e); why != "" {
		m.hintRefused("Not possible: " + why)
		return
	}
	source, _ := b.source(e.source)
	e.Snippet = fitted(e.Snippet, b.program)
	w := m.prompt()
	u := snippetUse{pane: b.pane, prompt: w, sn: e.Snippet, values: map[string]string{}, run: run && w == nil,
		list: b.list, listed: e.listed, key: e.key(), from: b.label(e.source), contents: source.Contents,
		program: b.program, system: b.system}
	u = u.at(u.program)
	m.placeScripts(u, func(u snippetUse) {
		if u.run {
			if _, ok := m.checkRun(u); !ok { // before anybody fills in values
				return
			}
		}
		names := e.names()
		if len(names) == 0 {
			m.finishSnippet(u)
			return
		}
		m.show(newSnippetFill(u, e.key(), names))
	})
}

func (m *Model) finishSnippet(u snippetUse) {
	// What runs in the pane may have changed while the values were typed.
	program := m.client.Pane(u.pane).Program
	if u = u.at(program); u.stale(program) {
		m.hintRefused("Not possible: the snippet is written for another shell than the one in front")
		return
	}
	var err error
	if u.files, err = m.scriptFiles(u); err != nil {
		m.hintRefused("Not possible: " + err.Error())
		return
	}
	line, why := m.snippetLineNow(u)
	if why != "" {
		m.hintRefused("Not possible: " + why)
		return
	}
	switch {
	case u.prompt != nil:
		m.withScripts(u, line, m.snippetToPrompt)
	case u.run:
		m.runSnippet(u, line)
	default:
		m.sendSnippet(u, line)
	}
}

// snippetLineNow is the line of u for what is in front in the pane, or why
// there is none.
func (m *Model) snippetLineNow(u snippetUse) (line, why string) {
	if why := m.lineProblem(u); why != "" {
		return "", why
	}
	line, err := u.line(u.values)
	if err != nil {
		return "", err.Error()
	}
	return line, ""
}

// lineProblem is why the line of u cannot go to what is in front in the pane now, "" for none.
func (m *Model) lineProblem(u snippetUse) string {
	program := m.client.Pane(u.pane).Program
	words := u.words(u.values)
	switch {
	case u.listed.Script != nil:
		if len(words) > 0 {
			if why := fishProblem(program, u.listed.Script.Args); why != "" {
				return why
			}
		}
	case u.sn.KindOf() != snippets.KindCommand:
		return ""
	default:
		// The shell may be another one than the list was opened for.
		if why := snippetProblem(u.sn); why != "" {
			return why
		}
		if len(words) > 0 {
			if why := fishProblem(program, u.sn.Command); why != "" {
				return why
			}
		}
	}
	return u.valueProblem(program, words)
}

const tooOldForLines = "Not inserted: the running session is too old for line breaks"

// sayUnfit says why a line cannot go where it was to, with the update if versions are the reason.
func (m *Model) sayUnfit(why string) {
	if why == tooOldForLines {
		m.tellOutdated(m.machine.now.ID, "Inserting line breaks")
		return
	}
	m.hintRefused(why)
}

// unfit is why line cannot go where u wants it, "" if it can.
func (m *Model) unfit(u snippetUse, line string) string {
	_, tab := m.paneByID(u.pane)
	switch w := u.prompt; {
	case w != nil && !slices.Contains(m.prompts, w):
		return "The prompt was closed, nothing was put in"
	case w != nil && (w.editor == nil || w.writing):
		return "The prompt takes no text now, nothing was put in"
	case w != nil:
		return ""
	case tab == nil:
		return "The pane has ended, nothing was put in"
	case u.stale(m.client.Pane(u.pane).Program):
		return "Not inserted: another shell runs in the terminal now"
	case m.lineProblem(u) != "":
		return "Not inserted: " + m.lineProblem(u)
	case len(line) > pasteChunk:
		return "Not inserted: the text is too long"
	case !m.client.Can(proto.CapPasteGuard) && strings.ContainsFunc(line, unicode.IsControl):
		return tooOldForLines
	}
	return ""
}

func (m *Model) snippetToPrompt(u snippetUse, line string) {
	if why := m.unfit(u, line); why != "" {
		m.sayUnfit(why)
		return
	}
	m.promptPaste(u.prompt, snippetValue(line))
	u.used()
}

// sendSnippet puts line into the pane of u, once the scripts it runs lie there.
func (m *Model) sendSnippet(u snippetUse, line string) { m.withScripts(u, line, m.pasteSnippet) }

// pasteSnippet pastes line into the pane of u and, to run it, presses enter once the
// paste is through.
func (m *Model) pasteSnippet(u snippetUse, line string) {
	if why := m.unfit(u, line); why != "" {
		m.sayUnfit(why)
		return
	}
	pane := u.pane
	m.focusPane(pane)
	req := api.PanePaste{Pane: pane, Text: line, NeedBracketed: m.client.Can(proto.CapPasteGuard)}
	m.client.Call(api.MethodPanePaste, req, func(_ json.RawMessage, err error) {
		if err == nil {
			u.used()
		}
		switch {
		case err != nil:
			m.hintRefused("Not inserted: " + reasonOf(err))
		case !u.run:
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
