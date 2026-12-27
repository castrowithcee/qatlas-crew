package ui

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
)

// checkRun asks the list whether to ask before the snippet runs. ok is false
// where it cannot run, which the person has been told then.
func (m *Model) checkRun(u snippetUse) (ask, ok bool) {
	ask, err := u.list.Check(u.listed)
	switch {
	case errors.Is(err, snippets.ErrChanged):
		m.listSnippets(m.readSnippets(u.pane), u.key)
		m.informOver(m.pop, "Nothing run", "The snippet changed meanwhile and was read again.")
	case err != nil:
		m.hintRefused("Not run: " + err.Error())
	default:
		return ask, true
	}
	return false, false
}

// runSnippet sends line to run it, after the question the list wants.
func (m *Model) runSnippet(u snippetUse, line string) {
	switch ask, ok := m.checkRun(u); {
	case !ok:
	case !ask:
		m.sendSnippet(u, line)
	case u.listed.Own:
		m.show(&dialog{title: "Run " + clean(u.sn.Name, false) + "?", lines: strings.Split(clean(line, true), "\n"),
			buttons: []string{"Run", "Cancel"}, accept: func(m *Model) { m.agreedSnippet(u, line) }})
	default:
		m.askForeignSnippet(u, line)
	}
}

// askForeignSnippet shows all of a snippet of others before it runs.
func (m *Model) askForeignSnippet(u snippetUse, line string) {
	lines := []string{clean(u.sn.Name+" comes from "+u.from+". Crew asks again when it has changed.", false), ""}
	lines = append(lines, shownLines(line)...)
	if u.listed.Script == nil && strings.TrimRight(u.sn.Command, "\n") != line {
		lines = append(append(lines, "", "As the snippet stores it:"), shownLines(u.sn.Command)...)
	}
	scripts, err := u.list.Scripts(u.listed)
	switch {
	case errors.Is(err, snippets.ErrChanged):
		m.listSnippets(m.readSnippets(u.pane), u.key)
		m.informOver(m.pop, "Nothing run", "The snippet changed meanwhile and was read again.")
		return
	case err != nil:
		m.hintRefused("Not run: " + err.Error())
		return
	}
	for _, s := range scripts {
		lines = append(lines, "", "scripts/"+clean(s.Path, false)+":")
		lines = append(lines, shownLines(strings.ReplaceAll(string(s.Content), "\r\n", "\n"))...)
	}
	m.show(&dialog{title: "Run this for the first time?", width: snippetFormWidth, whole: true, lines: lines,
		buttons: []string{"Run", "Cancel"}, accept: func(m *Model) { m.agreedSnippet(u, line) }})
}

// shownLines are the lines of text with each character that would not show by
// its number, as it goes into the terminal all the same.
func shownLines(text string) []string {
	var out strings.Builder
	for _, r := range strings.ReplaceAll(strings.TrimRight(text, "\n"), "\t", "    ") {
		if r != '\n' && (harmful(r) || unicode.Is(unicode.Cf, r)) {
			fmt.Fprintf(&out, "<%U>", r)
		} else {
			out.WriteRune(r)
		}
	}
	return strings.Split(out.String(), "\n")
}

// agreedSnippet remembers the yes for the content that was shown and runs it,
// unless that has changed since.
func (m *Model) agreedSnippet(u snippetUse, line string) {
	// Where it cannot be remembered for another reason, the next run asks again.
	if err := u.list.Confirm(u.listed); errors.Is(err, snippetlist.ErrUnconfirmable) {
		m.hintRefused("Not run: " + err.Error())
		return
	}
	if _, ok := m.checkRun(u); ok {
		m.sendSnippet(u, line)
	}
}
