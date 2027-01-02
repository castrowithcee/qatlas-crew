package ui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/snippets"

	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

// The page of the values of a snippet: all of them at once, with the line they
// make above. What is typed stays in the window and is kept nowhere.

const (
	partRun     = "run"
	partInsert  = "insert"
	partPreview = "preview"

	// Stand for a value while the places of the values are looked for. The characters between them show how the
	// quoting around a value escapes it.
	markFrom, markTo, markProbe = "\uE000", "\uE001", "'$"
	// The same for a value that the quotes of a command of several lines leave as it is.
	plainFrom, plainTo = "qcrew-value-", "-here"
)

// snippetFill is the window that asks for the values.
type snippetFill struct {
	use    snippetUse
	entry  string // the key of the snippet in the list
	names  []string
	inputs map[string]*renaming

	focus         string
	top, ptop     int  // the first row of the fields and of the preview
	follow        bool // the fields scroll to the part with the keyboard
	followPreview bool // the preview scrolls to the value being typed

	Selection
}

func newSnippetFill(u snippetUse, key string, names []string) *snippetFill {
	s := &snippetFill{use: u, entry: key, names: names, inputs: map[string]*renaming{}, focus: fillField(names[0])}
	for _, name := range names {
		in := &renaming{Line: line.Line{Breaks: true}}
		in.Insert(u.sn.Variables[name].Default)
		s.inputs[name] = in
	}
	return s
}

func fillField(name string) string { return "var:" + name }

func fillChoice(name string, i int) string { return "choice:" + name + ":" + strconv.Itoa(i) }

// values are those of the fields, without what could act as a key.
func (s *snippetFill) values() map[string]string {
	out := map[string]string{}
	for name, in := range s.inputs {
		out[name] = snippetValue(in.String())
	}
	return out
}

// valueAt is the value the shell cannot take, "" if it is none of them alone.
func (s *snippetFill) valueAt(m *Model) string {
	values := s.values()
	for _, name := range s.names {
		one := map[string]string{name: values[name]}
		if valueProblem(m.client.Pane(s.use.pane).Program, several(s.use.sn), one) != "" && strings.Contains(values[name], `\`) {
			return name
		}
	}
	return ""
}

// problem is why the shell in front cannot take the values, "" for none.
func (s *snippetFill) problem(m *Model) string {
	if s.use.sn.KindOf() != snippets.KindCommand {
		return ""
	}
	return valueProblem(m.client.Pane(s.use.pane).Program, several(s.use.sn), s.use.words(s.values()))
}

func (s *snippetFill) canRun(m *Model) bool { return s.use.prompt == nil && m.side.snippetRun() }

func (s *snippetFill) submit(m *Model, run bool) {
	if s.problem(m) != "" {
		if name := s.valueAt(m); name != "" {
			s.focus, s.follow = fillField(name), true
		}
		m.relayout()
		return // the window says why
	}
	u := s.use
	u.values, u.run = s.values(), run
	m.closePopup()
	m.client.Ordered(func() { m.finishSnippet(u) })
}

// cancel goes back to the list.
func (s *snippetFill) cancel(m *Model) { m.listSnippets(m.readSnippets(s.use.pane), s.entry) }

func (s *snippetFill) gone(*Model) bool { return false }

// previewPart is a piece of the line above the fields. name is that of the
// value it is, "" for the text around them.
type previewPart struct {
	text, name string
	empty      bool // nothing is typed for it, the text is its {{name}}
}

// snippetPreview is the line of the values in pieces. A value that is still
// empty shows as its {{name}}.
func snippetPreview(u snippetUse, names []string, values map[string]string) ([]previewPart, error) {
	if u.listed.Script != nil {
		return scriptPreview(u, names, values)
	}
	marks := map[string]string{}
	for i, name := range names {
		marks[name] = markFrom + strconv.Itoa(i) + markProbe + markTo
		// The mark needs the quotes that sh gives the value.
		switch escaped := escapes(values[name], several(u.sn)); {
		case u.sn.KindOf() != snippets.KindCommand || u.sn.ShellOf() == snippets.ShellPowerShell:
		case escaped:
			marks[name] += "\n"
		case several(u.sn):
			marks[name] = plainFrom + strconv.Itoa(i) + plainTo
		}
	}
	template, err := u.line(marks)
	if err != nil {
		return nil, err
	}
	parts := []previewPart{{text: template}}
	for _, name := range names {
		for _, form := range valueForms(u.sn) {
			// How the mark stands in the line, and the value in its place.
			mark, err := form(marks[name])
			if err != nil {
				return nil, err
			}
			value := previewPart{name: name, empty: values[name] == ""}
			if value.text, err = form(values[name]); err != nil {
				return nil, err
			}
			if value.empty {
				value.text = "{{" + name + "}}"
			}
			parts = splitParts(parts, mark, value)
		}
	}
	return trimParts(parts), nil
}

// valueForms are the ways a value of sn can stand in its line: with quotes of its own, or escaped for the single or
// double quotes that the command has around it. The first one holds the others.
func valueForms(sn snippets.Snippet) []func(string) (string, error) {
	form := func(command, before, after string) func(string) (string, error) {
		one := sn
		one.Command = command
		if several(sn) {
			one.Command, before = "\n"+command, "\n"+before
		}
		return func(value string) (string, error) {
			out, err := snippetText(one, snippets.Values{Named: map[string]string{"value": value}})
			return strings.TrimSuffix(strings.TrimPrefix(out, before), after), err
		}
	}
	forms := []func(string) (string, error){form("{{value}}", "", "")}
	if sn.KindOf() == snippets.KindText {
		return forms
	}
	forms = append(forms, form("'x{{value}}'", "'x", "'"))
	// Double quotes of sh end before a value, only PowerShell keeps it inside them.
	if sn.ShellOf() == snippets.ShellPowerShell {
		forms = append(forms, form(`"x{{value}}"`, `"x`, `"`))
	}
	return forms
}

// splitParts puts value wherever mark stands in the text around the values.
func splitParts(parts []previewPart, mark string, value previewPart) []previewPart {
	var out []previewPart
	for _, p := range parts {
		if p.name != "" {
			out = append(out, p)
			continue
		}
		for i, text := range strings.Split(p.text, mark) {
			if i > 0 {
				out = append(out, value)
			}
			out = append(out, previewPart{text: text})
		}
	}
	return out
}

// trimParts drops the line breaks at the end, as snippetLine does.
func trimParts(parts []previewPart) []previewPart {
	for _, p := range slices.Backward(parts) {
		i := len(parts) - 1
		parts[i].text = strings.TrimRight(p.text, "\n")
		if parts[i].text != "" {
			break
		}
		parts = parts[:i]
	}
	return parts
}
