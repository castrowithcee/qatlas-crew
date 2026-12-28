package config

import (
	"bytes"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// editEntry returns data with the entry name under keys set to items, removed if
// items is nil. All other lines stay. Comment lines stay in any case.
func editEntry(data []byte, name string, items []string) ([]byte, error) {
	root, err := rootMapping(data)
	if err != nil {
		return nil, err
	}
	at := -1
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "keys" {
			at = i
		}
	}
	d := &yamlLines{lines: bytes.SplitAfter(data, []byte("\n")), eol: "\n"}
	if bytes.Contains(data, []byte("\r\n")) {
		d.eol = "\r\n"
	}
	if at < 0 {
		if items == nil {
			return data, nil
		}
		pad := strings.Repeat(" ", root.Column-1)
		return appendLine(appendLine(data, pad+"keys:"), pad+"  "+name+": "+render(items)), nil
	}
	keys, value := root.Content[at], root.Content[at+1]
	end := len(d.lines)
	if at+2 < len(root.Content) {
		end = root.Content[at+2].Line - 1
	}
	switch {
	case value.Kind == yaml.MappingNode && len(value.Content) > 0:
		if value.Style&yaml.FlowStyle != 0 {
			return nil, errByHand
		}
		err = d.editMapping(value, end, name, items)
	case value.Tag == "!!null" || value.Kind == yaml.MappingNode:
		if items == nil {
			return data, nil
		}
		err = d.fill(keys, value, name+": "+render(items))
	default:
		return nil, errByHand
	}
	if err != nil {
		return nil, err
	}
	return bytes.Join(d.lines, nil), nil
}

type yamlLines struct {
	lines [][]byte
	eol   string
}

// fill puts the first entry under an empty keys setting.
func (d *yamlLines) fill(keys, value *yaml.Node, entry string) error {
	n := keys.Line - 1
	line := strings.TrimRight(string(d.lines[n]), "\r\n")
	if value.Line == keys.Line {
		line = emptyValue.ReplaceAllString(line, ":$1")
	} else if value.Tag != "!!null" {
		return errByHand
	}
	d.lines[n] = []byte(line + d.eol)
	d.insert(n+1, strings.Repeat(" ", keys.Column+1)+entry)
	return nil
}

var emptyValue = regexp.MustCompile(`:[ \t]*(?:\{[ \t]*\}|~|null|Null|NULL)([ \t]*(?:#.*)?)$`)

func (d *yamlLines) insert(at int, texts ...string) {
	if at > 0 && !bytes.HasSuffix(d.lines[at-1], []byte("\n")) {
		d.lines[at-1] = append(slices.Clone(d.lines[at-1]), d.eol...)
	}
	var add [][]byte
	for _, t := range texts {
		add = append(add, []byte(t+d.eol))
	}
	d.lines = slices.Insert(d.lines, at, add...)
}

// blockEnd is the line after the last one of an entry that runs up to end,
// without the blank lines and comments that follow it.
func (d *yamlLines) blockEnd(start, end int) int {
	for end > start+1 && blankOrComment(d.lines[end-1]) {
		end--
	}
	return end
}

func blankOrComment(line []byte) bool {
	t := strings.TrimSpace(string(line))
	return t == "" || t[0] == '#' || t == "..." || t == "---"
}

// editMapping changes one entry of keys, whose lines end before end.
func (d *yamlLines) editMapping(m *yaml.Node, end int, name string, items []string) error {
	var found []int
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == name {
			found = append(found, i)
		}
	}
	switch {
	case items == nil:
		for _, i := range slices.Backward(found) { // from the end, so that earlier line numbers hold
			d.remove(d.bounds(m, i, end))
		}
		return nil
	case len(found) == 0:
		_, stop := d.bounds(m, len(m.Content)-2, end)
		d.insert(stop, strings.Repeat(" ", m.Column-1)+name+": "+render(items))
		return nil
	case len(found) > 1:
		return errByHand
	}
	return d.replaceEntry(m.Content[found[0]], m.Content[found[0]+1], items)
}

// bounds are the lines of the entry of m at i.
func (d *yamlLines) bounds(m *yaml.Node, i, end int) (int, int) {
	if i+2 < len(m.Content) {
		end = m.Content[i+2].Line - 1
	}
	start := m.Content[i].Line - 1
	return start, d.blockEnd(start, end)
}

// remove deletes the lines of an entry but its comments.
func (d *yamlLines) remove(start, stop int) {
	for n := stop - 1; n >= start; n-- {
		if n == start || !blankOrComment(d.lines[n]) {
			d.lines = slices.Delete(d.lines, n, n+1)
		}
	}
}

func (d *yamlLines) replaceEntry(key, value *yaml.Node, items []string) error {
	switch {
	case value.Kind == yaml.SequenceNode && value.Style&yaml.FlowStyle == 0:
		return d.editList(key, value, items)
	case value.Kind == yaml.SequenceNode:
		return d.replaceFlow(value, render(items))
	case value.Kind != yaml.ScalarNode || value.Line != key.Line && value.Tag != "!!null":
		return errByHand
	}
	data, err := replaceValue(bytes.Join(d.lines, nil), key, render(items))
	if err == nil {
		d.lines = bytes.SplitAfter(data, []byte("\n"))
	}
	return err
}

// editList changes a list with an item on each line: those that stay keep their line.
func (d *yamlLines) editList(key, value *yaml.Node, items []string) error {
	left := slices.Clone(items)
	var drop []int
	prefix, last := "", 0
	for _, item := range value.Content {
		n := item.Line - 1
		line := string(d.lines[n])
		dash := strings.Index(line, "- ")
		if item.Kind != yaml.ScalarNode || item.Anchor != "" || dash < 0 || strings.TrimSpace(line[:dash]) != "" {
			return errByHand
		}
		prefix, last = line[:dash+2], n
		if i := slices.Index(left, item.Value); i >= 0 {
			left = slices.Delete(left, i, i+1)
		} else {
			drop = append(drop, n)
		}
	}
	if len(value.Content) == 0 {
		return errByHand
	}
	if len(drop) == len(value.Content) && slices.Equal(items, []string{""}) {
		for _, n := range slices.Backward(drop) {
			d.lines = slices.Delete(d.lines, n, n+1)
		}
		text := strings.TrimRight(string(d.lines[key.Line-1]), "\r\n")
		colon := strings.IndexByte(text, ':')
		d.lines[key.Line-1] = []byte(text[:colon+1] + ` ""` + text[colon+1:] + d.eol)
		return nil
	}
	var add []string
	for _, s := range left {
		add = append(add, prefix+quote(s))
	}
	d.insert(last+1, add...)
	for _, n := range slices.Backward(drop) {
		d.lines = slices.Delete(d.lines, n, n+1)
	}
	return nil
}

// replaceFlow puts text in place of a list in brackets on one line.
func (d *yamlLines) replaceFlow(value *yaml.Node, text string) error {
	line := []rune(string(d.lines[value.Line-1]))
	start := value.Column - 1
	if start >= len(line) || line[start] != '[' {
		return errByHand
	}
	var inQuote rune
	for i := start + 1; i < len(line); i++ {
		switch r := line[i]; {
		case inQuote == '"' && r == '\\':
			i++
		case inQuote != 0:
			if r == inQuote {
				inQuote = 0
			}
		case r == '"' || r == '\'':
			inQuote = r
		case r == ']':
			d.lines[value.Line-1] = []byte(string(line[:start]) + text + string(line[i+1:]))
			return nil
		}
	}
	return errByHand
}

var plainKeyText = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+.-]*$`)

func quote(s string) string {
	if plainKeyText.MatchString(s) && !slices.Contains([]string{"null", "true", "false"}, strings.ToLower(s)) {
		return s
	}
	if s == "" {
		return `""`
	}
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func render(items []string) string {
	if len(items) == 1 {
		return quote(items[0])
	}
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = quote(s)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// onlyKeysChanged checks that data differs from before in the settings and
// actions of these names alone.
func onlyKeysChanged(before, data []byte, names []string) error {
	old, err := otherSettings(before, names)
	if err != nil {
		return errByHand
	}
	now, err := otherSettings(data, names)
	if err != nil || !reflect.DeepEqual(old, now) {
		return errByHand
	}
	return nil
}

func otherSettings(data []byte, names []string) ([]setting, error) {
	root, err := rootMapping(data)
	if err != nil {
		return nil, err
	}
	touched := func(s setting) bool { return slices.Contains(names, s.name) }
	var out []setting
	for i := 0; i+1 < len(root.Content); i += 2 {
		k, v := root.Content[i], root.Content[i+1]
		pair := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{k, v}}
		switch {
		case k.Value != "keys":
			out = append(out, slices.DeleteFunc(settings(pair), touched)...)
		case v.Kind == yaml.MappingNode:
			out = append(out, slices.DeleteFunc(settings(v), touched)...)
		}
	}
	return out, nil
}
