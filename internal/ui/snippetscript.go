package ui

import (
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

// Scripts on their way into a pane: where their files lie, what line they make
// and why they make none.

// scripts are the paths of the scripts that u runs, in their source.
func (u snippetUse) scripts() []string {
	if sc := u.listed.Script; sc != nil {
		return []string{sc.Path}
	}
	need, _ := u.sn.Needs()
	return need.Scripts
}

// scriptFiles says where each script that u runs lies on the computer of the
// terminal, by its path in the source. On another machine that is what
// placeScripts found out before, nil without.
func (m *Model) scriptFiles(u snippetUse) (map[string]string, error) {
	paths := u.scripts()
	switch {
	case len(paths) == 0:
		return nil, nil
	case programKey(m.client.Pane(u.pane).Program) == "ssh":
		return nil, errors.New("ssh runs in this terminal, and Crew does not know the computer behind it")
	case m.side.Host != "":
		return u.files, m.takesScripts(u.system)
	}
	if sc := u.listed.Script; sc != nil {
		return map[string]string{sc.Path: sc.File}, nil
	}
	return u.contents.ScriptFiles(u.sn, nil)
}

// line is what goes into the pane with values.
func (u snippetUse) line(values map[string]string) (string, error) {
	if sc := u.listed.Script; sc != nil {
		return sc.Line(u.shell, snippets.Target{Path: u.files[sc.Path], OS: u.system}, snippets.Values{Named: values})
	}
	return snippetLine(u.sn, snippets.Values{Named: values, Scripts: u.files})
}

// scriptWord starts the names of the paths among words.
const scriptWord = "script "

// words are all that the line holds as words of their own: the values and the
// paths of the scripts.
func (u snippetUse) words(values map[string]string) map[string]string {
	out := map[string]string{}
	for name, v := range values {
		out["value "+name] = v
	}
	for at, file := range u.files {
		out[scriptWord+at] = file
	}
	return out
}

// lost are the scripts that e refers to and its source does not have.
func (b snippetBook) lost(e snippetEntry) []string {
	s, ok := b.source(e.source)
	if !ok || e.script() {
		return nil
	}
	return s.Contents.MissingScripts(e.Snippet)
}

// problem is why e cannot be used in a pane, "" for none.
func (b snippetBook) problem(e snippetEntry) string {
	if len(b.lost(e)) > 0 {
		return "a script it refers to is missing"
	}
	sc := e.listed.Script
	if sc == nil {
		return snippetProblem(fitted(e.Snippet, b.program))
	}
	need, err := sc.Needs()
	if err == nil {
		_, err = sc.Interpreter(b.system)
	}
	switch {
	case err != nil:
		return err.Error()
	case need.List:
		return "{} stands for chosen files, which a pane does not have"
	}
	return ""
}

// names are the values to ask for before e gives a line.
func (e snippetEntry) names() []string {
	if sc := e.listed.Script; sc != nil {
		need, _ := sc.Needs()
		return need.Names
	}
	need, _ := e.Needs()
	return need.Names
}

// scriptPreview is the line of a script in pieces. A value may stand inside of
// an argument, so it is put where its mark stands in the line, and the line is
// shown in one piece where that does not give what goes into the pane.
func scriptPreview(u snippetUse, names []string, values map[string]string) ([]previewPart, error) {
	marks := map[string]string{}
	for i, name := range names {
		marks[name] = markFrom + string(rune('\uE100'+i)) + markTo
	}
	template, err := u.line(marks)
	if err != nil {
		return nil, err
	}
	line, err := u.line(values)
	if err != nil {
		return nil, err
	}
	quote := `'\''`
	if u.shell == snippets.ShellPowerShell {
		quote = "''"
	}
	parts, filled := []previewPart{{text: template}}, template
	for _, name := range names {
		value := previewPart{name: name, empty: values[name] == "", text: strings.ReplaceAll(values[name], "'", quote)}
		filled = strings.ReplaceAll(filled, marks[name], value.text)
		if value.empty {
			value.text = "{{" + name + "}}"
		}
		parts = splitParts(parts, marks[name], value)
	}
	if filled != line {
		return []previewPart{{text: line}}, nil
	}
	return slices.DeleteFunc(parts, func(p previewPart) bool { return p.text == "" }), nil
}
