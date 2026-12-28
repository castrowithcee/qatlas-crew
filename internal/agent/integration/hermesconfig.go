package integration

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// hermesPlugin is the name under which Hermes knows the plugin.
const hermesPlugin = "qcrew-agent-state"

var errHermesConfig = errors.New("the plugin list cannot be changed without changing other settings; " +
	"edit plugins.enabled by hand")

// hermesSettings switches the plugin on in config.yaml.
func hermesSettings(_ Env, dir, _ string, remove bool) (settingsPlan, error) {
	return one(planHermes(dir, hermesPlugin, remove))
}

// planHermes switches the plugin name on in config.yaml, or off.
func planHermes(dir, name string, remove bool) (*edit, error) {
	return planFile(filepath.Join(dir, "config.yaml"), remove,
		func(file []byte) ([]byte, error) { return setHermesPlugin(file, name, true) },
		func(file []byte) ([]byte, error) { return setHermesPlugin(file, name, false) })
}

// setHermesPlugin returns the file with the plugin name in its list, or without it.
// The list is plugins.enabled or plugins itself. All other bytes stay. A nil
// file does not exist yet.
func setHermesPlugin(file []byte, name string, enable bool) ([]byte, error) {
	data, marked := bytes.CutPrefix(file, byteOrderMark)
	root, err := readYAML(data)
	if err != nil {
		return nil, err
	}
	text := newYAMLText(data)
	changed, err := text.setPlugin(root, name, enable)
	if err != nil || !changed {
		return file, err
	}
	out := []byte(strings.Join(text.lines, ""))
	if err := checkHermes(data, out, name, enable); err != nil {
		return nil, err
	}
	return withMark(out, marked), nil
}

// readYAML returns the mapping of a file, nil for an empty one.
func readYAML(data []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("not valid YAML: %w", err)
	}
	if err := dec.Decode(&yaml.Node{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("the file holds more than one YAML document")
	}
	switch root := doc.Content[0]; {
	case root.Kind == yaml.MappingNode:
		return root, nil
	case isEmpty(root):
		return nil, nil
	}
	return nil, errors.New("the file does not hold a YAML mapping")
}

func isEmpty(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null" && n.Value == ""
}

func lookup(n *yaml.Node, key string) (k, v *yaml.Node) {
	if n == nil {
		return nil, nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i], n.Content[i+1]
		}
	}
	return nil, nil
}

// yamlText is a file as lines, each with its line break.
type yamlText struct {
	lines []string
	eol   string
}

func newYAMLText(data []byte) *yamlText {
	t := &yamlText{lines: strings.SplitAfter(string(data), "\n"), eol: "\n"}
	if t.lines[len(t.lines)-1] == "" {
		t.lines = t.lines[:len(t.lines)-1]
	}
	if bytes.Contains(data, []byte("\r\n")) {
		t.eol = "\r\n"
	}
	return t
}

// insert puts lines in front of the line at index at.
func (t *yamlText) insert(at int, lines ...string) {
	if at > 0 && !strings.HasSuffix(t.lines[at-1], "\n") {
		t.lines[at-1] += t.eol
	}
	for i := range lines {
		lines[i] += t.eol
	}
	t.lines = slices.Insert(t.lines, at, lines...)
}

func (t *yamlText) setPlugin(root *yaml.Node, name string, enable bool) (bool, error) {
	key, plugins := lookup(root, "plugins")
	switch {
	case key == nil:
		if enable {
			t.insert(len(t.lines), "plugins:", "  enabled:", "    - "+name)
		}
		return enable, nil
	case plugins.Kind == yaml.SequenceNode:
		return t.setItem(key, plugins, name, enable)
	case isEmpty(plugins):
		if enable {
			t.insert(key.Line, "  enabled:", "    - "+name)
		}
		return enable, nil
	case plugins.Kind != yaml.MappingNode:
		return false, errHermesConfig
	}
	enabledKey, enabled := lookup(plugins, "enabled")
	switch {
	case enabledKey == nil:
		if enable {
			indent := "  "
			if len(plugins.Content) > 0 {
				indent = strings.Repeat(" ", plugins.Content[0].Column-1)
			}
			t.insert(key.Line, indent+"enabled:", indent+"  - "+name)
		}
		return enable, nil
	case enabled.Kind == yaml.SequenceNode:
		return t.setItem(enabledKey, enabled, name, enable)
	case isEmpty(enabled):
		if enable {
			t.insert(enabledKey.Line, strings.Repeat(" ", enabledKey.Column+1)+"- "+name)
		}
		return enable, nil
	}
	return false, errHermesConfig
}

// setItem changes the list under key.
func (t *yamlText) setItem(key, list *yaml.Node, name string, enable bool) (bool, error) {
	var ours []*yaml.Node
	for _, item := range list.Content {
		if item.Kind == yaml.ScalarNode && item.Value == name {
			ours = append(ours, item)
		}
	}
	if enable == (len(ours) > 0) {
		return false, nil
	}
	flow := list.Style&yaml.FlowStyle != 0
	switch {
	case enable && flow:
		return true, t.addFlow(list, name)
	case enable:
		at := t.dash(list.Content[0])
		if at < 0 {
			return false, errHermesConfig
		}
		line := t.lines[at]
		t.insert(at, line[:len(line)-len(strings.TrimLeft(line, " "))]+"- "+name)
		return true, nil
	}
	for _, item := range slices.Backward(ours) {
		var err error
		if flow {
			err = t.dropFlow(item, name)
		} else {
			err = t.dropBlock(item)
		}
		if err != nil {
			return false, err
		}
	}
	if !flow && len(ours) == len(list.Content) {
		t.emptyList(key.Line - 1)
	}
	return true, nil
}

// column is the byte offset of the node in its line.
func (t *yamlText) column(n *yaml.Node) int {
	line, at := t.lines[n.Line-1], 0
	for range n.Column - 1 {
		_, size := utf8.DecodeRuneInString(line[at:])
		at += size
	}
	return at
}

func (t *yamlText) addFlow(list *yaml.Node, name string) error {
	at := t.column(list)
	line := t.lines[list.Line-1]
	open := strings.IndexByte(line[at:], '[')
	if open < 0 {
		return errHermesConfig
	}
	at += open + 1
	entry := name
	if len(list.Content) > 0 {
		entry += ", "
	}
	t.lines[list.Line-1] = line[:at] + entry + line[at:]
	return nil
}

// dropFlow takes an item out of a list in brackets, with its comma.
func (t *yamlText) dropFlow(item *yaml.Node, name string) error {
	from := t.column(item)
	line := t.lines[item.Line-1]
	length := len(name)
	if item.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0 {
		length += 2
	}
	if from+length > len(line) || !strings.Contains(line[from:from+length], name) {
		return errHermesConfig
	}
	head, tail := line[:from], line[from+length:]
	if rest, ok := strings.CutPrefix(strings.TrimLeft(tail, " "), ","); ok {
		tail = strings.TrimLeft(rest, " ")
	} else if rest, ok := strings.CutSuffix(strings.TrimRight(head, " "), ","); ok {
		head = rest
	}
	t.lines[item.Line-1] = head + tail
	return nil
}

// dash is the line with the "-" of an item of a block list, -1 if not found.
func (t *yamlText) dash(item *yaml.Node) int {
	for at := item.Line - 1; at >= 0; at-- {
		text := strings.TrimSpace(t.lines[at])
		if strings.HasPrefix(text, "-") {
			return at
		}
		if at < item.Line-1 && text != "" && !strings.HasPrefix(text, "#") {
			break
		}
	}
	return -1
}

// dropBlock takes the lines of an item out; comments between them stay.
func (t *yamlText) dropBlock(item *yaml.Node) error {
	at := t.dash(item)
	if at < 0 {
		return errHermesConfig
	}
	last := item.Line - 1
	t.lines = slices.Delete(t.lines, last, last+1)
	if at != last {
		t.lines = slices.Delete(t.lines, at, at+1)
	}
	return nil
}

// emptyList keeps a list that lost its last item a list.
func (t *yamlText) emptyList(at int) {
	line := t.lines[at]
	text := strings.TrimRight(line, "\r\n")
	end := len(text)
	if comment := strings.Index(text, " #"); comment >= 0 {
		end = comment
	}
	head := strings.TrimRight(text[:end], " \t")
	t.lines[at] = head + " []" + line[len(head):]
}

// checkHermes makes sure that the two files differ by the plugin only: lines
// alone cannot express every way YAML has.
func checkHermes(before, after []byte, name string, enable bool) error {
	var want, got map[string]any
	if yaml.Unmarshal(before, &want) != nil || yaml.Unmarshal(after, &got) != nil {
		return errHermesConfig
	}
	if want == nil {
		want = map[string]any{}
	}
	change := func(list any) []any {
		items, _ := list.([]any)
		items = slices.DeleteFunc(slices.Clone(items), func(v any) bool { return v == name })
		if enable {
			items = slices.Insert(items, 0, any(name))
		}
		if items == nil {
			items = []any{}
		}
		return items
	}
	switch plugins := want["plugins"].(type) {
	case []any:
		want["plugins"] = change(plugins)
	case map[string]any:
		plugins["enabled"] = change(plugins["enabled"])
	default:
		want["plugins"] = map[string]any{"enabled": change(nil)}
	}
	if !reflect.DeepEqual(want, got) {
		return errHermesConfig
	}
	return nil
}
