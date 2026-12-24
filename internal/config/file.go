package config

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"go.yaml.in/yaml/v3"
)

// ErrChanged says that the file was changed since it was read, so nothing was written.
var ErrChanged = errors.New("the settings file was changed meanwhile")

// File is the settings file as read, for changing one setting of it.
type File struct {
	Config   Config
	Problems []Problem
	// Blocked says why nothing is written to this file, "" if it can be.
	Blocked string

	name  string
	path  string
	store *configfile.Store[[]byte]
	rev   configfile.Revision
	data  []byte // nil without a file
}

// ReadFile reads the settings file at path. A missing file has the defaults.
func ReadFile(path string) File {
	f := File{Config: Default(), name: filepath.Base(path), path: path, rev: configfile.RevisionAbsent}
	same := func(b []byte) ([]byte, error) { return b, nil }
	st, err := configfile.NewStore(path, configfile.Codec[[]byte]{
		Validate: func([]byte) error { return nil }, Encode: same, Decode: same,
	})
	if err != nil {
		f.Blocked = err.Error()
		return f
	}
	f.store = st
	data, rev, err := st.Snapshot()
	var missing *configfile.NotFoundError
	switch {
	case errors.As(err, &missing):
		return f
	case err != nil:
		f.Blocked = f.name + " cannot be read: " + err.Error()
		return f
	}
	var whole bool
	f.data, f.rev = append([]byte{}, data...), rev
	f.Config, f.Problems, whole = parse(path, data)
	if whole {
		f.Blocked = f.Problems[0].Error()
	}
	return f
}

// Value is the value in effect of the setting of this name: a bool, an int or a string.
func (f File) Value(name string) any {
	out := map[string]any{}
	data, err := yaml.Marshal(f.Config)
	if err != nil || yaml.Unmarshal(data, &out) != nil {
		return nil
	}
	return out[name]
}

// Unknown reports whether the setting of this name only has its default because the file or its value cannot be used.
func (f File) Unknown(name string) bool {
	return f.Blocked != "" || slices.ContainsFunc(f.Problems, func(p Problem) bool {
		return strings.HasPrefix(p.Msg, name+" must ")
	})
}

// Set writes one setting and leaves the rest of the file as it is. It writes nothing if the value is wrong, the file
// cannot be used or it is no longer as it was read, which is ErrChanged.
func (f File) Set(name string, value any) error {
	if f.Blocked != "" {
		return errors.New(f.Blocked)
	}
	text, node, err := scalar(value)
	if err != nil {
		return err
	}
	cfg := f.Config
	if msg := cfg.set(name, node); msg != "" {
		return errors.New(msg)
	}
	data, err := editDocument(f.data, name, text)
	if err != nil {
		return err
	}
	// A value can be fine alone and still clash with another line, such as a key.
	_, problems := Parse(f.name, data)
	for _, p := range problems {
		if !slices.ContainsFunc(f.Problems, func(old Problem) bool { return old.Msg == p.Msg }) {
			return errors.New(p.Msg)
		}
	}
	if _, err := f.store.SaveIfUnchanged(data, f.rev); errors.Is(err, configfile.ErrConflict) {
		return ErrChanged
	} else if err != nil {
		return err
	}
	return nil
}

// scalar is value as it stands in the file, plain where YAML reads it back unchanged.
func scalar(value any) (string, *yaml.Node, error) {
	text := fmt.Sprint(value)
	if s, ok := value.(string); ok {
		var back map[string]any
		if s == "" || yaml.Unmarshal([]byte("k: "+s), &back) != nil || back["k"] != any(s) {
			quoted, err := yaml.Marshal(s)
			if err != nil {
				return "", nil, err
			}
			text = strings.TrimSuffix(string(quoted), "\n")
		}
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte("k: "+text), &doc); err != nil || len(doc.Content) == 0 {
		return "", nil, fmt.Errorf("%q cannot be written to the settings file", value)
	}
	return text, doc.Content[0].Content[1], nil
}

var byteOrderMark = []byte("\ufeff")

var errByHand = errors.New("this line cannot be changed safely here. Edit the file by hand")

// editDocument returns data with the top level setting name set to text. All other bytes stay. A nil data is a
// file that does not exist yet.
func editDocument(data []byte, name, text string) ([]byte, error) {
	if data == nil {
		return fmt.Appendf(nil, "format: %d\n%s: %s\n", Format, name, text), nil
	}
	body, marked := bytes.CutPrefix(data, byteOrderMark)
	root, err := rootMapping(body)
	if err != nil {
		return nil, err
	}
	at := -1
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == name {
			at = i // the last one wins when reading
		}
	}
	var out []byte
	if at < 0 {
		out = appendLine(body, strings.Repeat(" ", root.Column-1)+name+": "+text)
	} else if out, err = replaceValue(body, root.Content[at], text); err != nil {
		return nil, err
	}
	if err := onlyChanged(root, out, name, text); err != nil {
		return nil, err
	}
	if marked {
		out = append(slices.Clone(byteOrderMark), out...)
	}
	return out, nil
}

func rootMapping(data []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errByHand
	}
	return doc.Content[0], nil
}

func appendLine(data []byte, line string) []byte {
	eol := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		eol = "\r\n"
	}
	out := slices.Clone(data)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, eol...)
	}
	return append(out, line+eol...)
}

// replaceValue puts text in place of the value on the line of key, before a comment.
func replaceValue(data []byte, key *yaml.Node, text string) ([]byte, error) {
	lines := bytes.SplitAfter(data, []byte("\n"))
	if key.Line < 1 || key.Line > len(lines) {
		return nil, errByHand
	}
	line := string(lines[key.Line-1])
	content := strings.TrimRight(line, "\r\n")
	start := 0
	for column := 1; column < key.Column && start < len(content); column++ {
		start += len(string([]rune(content[start:])[0]))
	}
	colon := strings.IndexByte(content[start:], ':')
	if colon < 0 {
		return nil, errByHand
	}
	head, rest := content[:start+colon+1], content[start+colon+1:]
	value := strings.TrimLeft(rest, " \t")
	gap := rest[:len(rest)-len(value)]
	end, ok := valueEnd(value)
	if !ok {
		return nil, errByHand
	}
	tail := value[end:]
	if end == 0 { // no value yet, perhaps a comment
		if tail != "" {
			tail = gap + tail
		}
		gap = " "
	} else if gap == "" {
		gap = " "
	}
	lines[key.Line-1] = []byte(head + gap + text + tail + line[len(content):])
	return bytes.Join(lines, nil), nil
}

// valueEnd is the length of the scalar that starts s. It is false for what does not end on its line.
func valueEnd(s string) (int, bool) {
	switch {
	case s == "" || s[0] == '#':
		return 0, true
	case strings.ContainsRune("&*!|>[{", rune(s[0])):
		return 0, false
	case s[0] == '"' || s[0] == '\'':
		return quotedEnd(s)
	}
	end := len(s)
	for _, comment := range []string{" #", "\t#"} {
		if i := strings.Index(s, comment); i >= 0 {
			end = min(end, i)
		}
	}
	return len(strings.TrimRight(s[:end], " \t")), true
}

func quotedEnd(s string) (int, bool) {
	quote := s[0]
	for i := 1; i < len(s); i++ {
		switch {
		case quote == '"' && s[i] == '\\':
			i++
		case s[i] != quote:
		case quote == '\'' && i+1 < len(s) && s[i+1] == quote:
			i++
		default:
			return i + 1, true
		}
	}
	return 0, false
}

// onlyChanged checks that data differs from before in the value of name alone.
func onlyChanged(before *yaml.Node, data []byte, name, text string) error {
	after, err := rootMapping(data)
	if err != nil {
		return errByHand
	}
	old, now := settings(before), settings(after)
	var want any
	if err := yaml.Unmarshal([]byte(text), &want); err != nil {
		return errByHand
	}
	added := !slices.ContainsFunc(old, func(s setting) bool { return s.name == name })
	if added {
		old = append(old, setting{name: name})
	}
	if len(old) != len(now) {
		return errByHand
	}
	last := -1
	for i, s := range old {
		if s.name == name {
			last = i
		}
	}
	for i, s := range old {
		if i == last {
			s.value = want
		}
		if !reflect.DeepEqual(s, now[i]) {
			return errByHand
		}
	}
	return nil
}

type setting struct {
	name  string
	value any
}

func settings(root *yaml.Node) []setting {
	var out []setting
	for i := 0; i+1 < len(root.Content); i += 2 {
		var v any
		if err := root.Content[i+1].Decode(&v); err != nil {
			v = err.Error()
		}
		out = append(out, setting{root.Content[i].Value, v})
	}
	return out
}
